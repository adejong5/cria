/**
 * Recording a short clip of someone speaking with the device's microphone,
 * for the server to write down. The clip is held in memory and given to
 * who asked for it: nothing is kept.
 */

/** A clip ends by itself after this long. */
export const MAX_SECONDS = 60

// The kinds of audio asked for, the first the browser can make: all of them the server takes.
const KINDS = ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4', 'audio/ogg;codecs=opus']

/** Whether this browser can record at all. That says nothing of whether the person lets it. */
export function canRecord(): boolean {
	return typeof MediaRecorder !== 'undefined' && typeof navigator !== 'undefined' && typeof navigator.mediaDevices?.getUserMedia === 'function'
}

/** The person, or the browser's settings, didn't let the microphone be used. */
export class MicRefused extends Error {}

/** A clip that is being recorded. */
export interface Recording {
	/** Ends it, and gives the clip. */
	stop(): Promise<Blob>
	/** Ends it, and throws the clip away. */
	cancel(): void
}

/**
 * Starts recording. The browser asks the person the first time. `full`
 * is called when the clip is as long as one may be: it is for the caller
 * to stop it then.
 */
export async function record(full: () => void): Promise<Recording> {
	let stream: MediaStream
	try {
		stream = await navigator.mediaDevices.getUserMedia({audio: true})
	} catch (error) {
		if (error instanceof DOMException && (error.name === 'NotAllowedError' || error.name === 'SecurityError')) {
			throw new MicRefused()
		}
		throw error
	}
	const letGo = () => stream.getTracks().forEach(track => track.stop())
	let recorder: MediaRecorder
	const kind = KINDS.find(each => MediaRecorder.isTypeSupported(each))
	try {
		recorder = new MediaRecorder(stream, kind ? {mimeType: kind} : undefined)
		recorder.start()
	} catch (error) {
		letGo()
		throw error
	}
	const parts: Blob[] = []
	recorder.ondataavailable = event => {
		if (event.data.size) {
			parts.push(event.data)
		}
	}
	const timer = setTimeout(full, MAX_SECONDS * 1000)
	const end = () => {
		clearTimeout(timer)
		letGo()
	}
	return {
		stop: () => new Promise<Blob>(resolve => {
			recorder.onstop = () => {
				end()
				resolve(new Blob(parts, {type: recorder.mimeType || kind || 'audio/webm'}))
			}
			recorder.stop()
		}),
		cancel() {
			recorder.onstop = null
			recorder.ondataavailable = null
			if (recorder.state !== 'inactive') {
				recorder.stop()
			}
			end()
		},
	}
}
