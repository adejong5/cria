import {computed, onBeforeUnmount, type Ref, ref} from 'vue'
import {sayProblem} from '@/client/problem'
import {transcribe, useAi} from '@/client/queries/ai'
import {canRecord, MicRefused, record, type Recording} from '@/tasks/recorder'
import {IN_APP} from '@/app/mode'

// Saying something in place of typing it: the microphone listens, the
// server writes down what was said, and whoever asked is given the words.
// One for each field that can be spoken into.

/**
 * What to say when the microphone was not allowed: where it is allowed
 * again. In a browser that is the site's settings; in the Android app,
 * which asks through Android, the app's permissions on the phone.
 */
export function micRefusedWords(inApp: boolean = IN_APP): string {
	return inApp
		? 'The microphone is not allowed for Cria. Allow it in your phone\'s settings, under the app\'s permissions, then try again.'
		: 'The microphone is blocked for this site. Allow it in the browser\'s settings, then try again.'
}

export interface Dictation {
	/** Whether the server writes down what is said and this browser can record it: the microphone is shown only then. */
	can: Ref<boolean>
	/** The microphone is on. */
	listening: Ref<boolean>
	/** What was said is being written down. */
	writing: Ref<boolean>
	/** The microphone's button: starts listening, and when it listens, takes what was said. */
	mic: () => Promise<void>
}

export function useDictation(field: {
	/** Whether the field is busy with something else: nothing is listened to or taken then. */
	blocked: () => boolean
	/** A problem to show, or none: the empty string. */
	says: (problem: string) => void
	/** Called when writing down starts and ends, for a field that can't be changed meanwhile. */
	writes?: (on: boolean) => void
	/** What was said, written down. Not called when nothing was heard, or when the field is gone by then. */
	heard: (text: string) => void | Promise<void>
}): Dictation {
	const {speech} = useAi()
	const can = computed(() => speech.value && canRecord())
	const listening = ref(false)
	const writing = ref(false)

	let recording: Recording | null = null
	let starting = false
	let gone = false
	onBeforeUnmount(() => {
		gone = true
		recording?.cancel()
		recording = null
	})

	async function mic(): Promise<void> {
		if (listening.value) {
			return take()
		}
		// Not while the last clip is still written down: its words are on their way.
		if (field.blocked() || starting || writing.value) {
			return
		}
		starting = true
		field.says('')
		try {
			const started = await record(() => void take())
			// Since the browser asked whether it may listen, the field is gone,
			// or it is busy: nobody would take what is said.
			if (gone || field.blocked()) {
				started.cancel()
				return
			}
			recording = started
			listening.value = true
		} catch (error) {
			field.says(error instanceof MicRefused ? micRefusedWords() : 'The microphone couldn\'t be used.')
		} finally {
			starting = false
		}
	}

	/** Ends listening and has the server write down what was said. */
	async function take(): Promise<void> {
		const taken = recording
		if (!taken || field.blocked()) {
			return
		}
		recording = null
		listening.value = false
		writing.value = true
		field.writes?.(true)
		let text: string
		try {
			// A clip with nothing in it (two quick taps) is not sent: nothing was heard.
			const clip = await taken.stop()
			text = clip.size ? await transcribe(clip) : ''
		} catch (error) {
			field.says(`${sayProblem(error, 'What you said couldn\'t be written down.')} You can type it instead.`)
			return
		} finally {
			writing.value = false
			field.writes?.(false)
		}
		// The field went away while it was written down: nobody is there to give it to.
		if (gone) {
			return
		}
		if (!text) {
			field.says('Nothing was heard. Try again, a little closer to the microphone.')
			return
		}
		await field.heard(text)
	}

	return {can, listening, writing, mic}
}
