<template>
	<!-- Nothing at all on a server that has attachments turned off. -->
	<section
		v-if="enabled"
		ref="root"
		class="flex flex-col gap-3"
		:class="dropping ? 'outline-2 outline-offset-4 outline-primary-text' : ''"
		:aria-labelledby="uid + '-heading'"
		data-attachments
	>
		<h3
			:id="uid + '-heading'"
			tabindex="-1"
			class="text-sm font-medium"
		>
			Attachments
			<span
				v-if="attachments.data.value?.length"
				class="font-normal text-muted"
			>{{ attachments.data.value.length }}</span>
		</h3>

		<p
			v-if="attachments.isError.value"
			class="text-sm text-danger"
			role="alert"
		>
			The attachments couldn't be loaded.
			<CButton
				look="plain"
				@click="attachments.refetch()"
			>
				Try again
			</CButton>
		</p>
		<p
			v-else-if="attachments.isPending.value"
			class="text-sm text-muted"
		>
			Loading…
		</p>
		<p
			v-else-if="!attachments.data.value?.length && !mayWrite"
			class="text-muted"
		>
			None
		</p>

		<ul
			v-if="attachments.data.value?.length"
			class="flex flex-col gap-2"
		>
			<li
				v-for="each in shown"
				:key="each.id"
				class="flex items-center gap-3 rounded-card border border-border p-2"
				:data-attachment="each.id"
			>
				<!-- A picture opens large; any other file is downloaded. -->
				<button
					v-if="each.picture"
					type="button"
					class="size-16 shrink-0 cursor-zoom-in overflow-hidden rounded-control bg-surface-alt focus-visible:outline-2 focus-visible:outline-primary-text"
					:aria-label="`Show ${each.name} large`"
					data-attachment-open
					@click="large = each"
				>
					<AttachmentThumb
						:task="task"
						:attachment="each.id"
						size="md"
						alt=""
					/>
				</button>
				<div class="flex min-w-0 flex-1 flex-col">
					<span class="break-words">{{ each.name }}</span>
					<span class="text-sm text-muted">{{ each.facts }}</span>
				</div>
				<template v-if="removing === each.id">
					<CButton
						look="danger"
						:busy="busyRemoving"
						data-attachment-remove-yes
						@click="remove(each.id)"
					>
						Remove
					</CButton>
					<CButton
						look="plain"
						:disabled="busyRemoving"
						@click="keep(each.id)"
					>
						Keep
					</CButton>
				</template>
				<template v-else>
					<CButton
						look="plain"
						:busy="downloading === each.id"
						:aria-label="`Download ${each.name}`"
						data-attachment-download
						@click="download(each.id, each.name)"
					>
						Download
					</CButton>
					<button
						v-if="mayWrite"
						type="button"
						class="inline-flex size-tap shrink-0 items-center justify-center rounded-card text-muted hover:text-text focus-visible:outline-2 focus-visible:outline-primary-text"
						:aria-label="`Remove ${each.name}`"
						data-attachment-remove
						@click="askRemove(each.id)"
					>
						<CloseIcon class="size-3.5" />
					</button>
				</template>
			</li>
		</ul>

		<!-- What is on its way to the server. -->
		<ul
			v-if="sending.length"
			class="flex flex-col gap-2"
			aria-label="Uploading"
		>
			<li
				v-for="each in sending"
				:key="each.key"
				class="flex items-center gap-3 rounded-card border border-border p-2"
				:data-upload="each.name"
			>
				<div class="flex min-w-0 flex-1 flex-col gap-1">
					<span class="break-words">{{ each.name }}</span>
					<progress
						class="h-2 w-full"
						:value="each.started ? each.sent : undefined"
						:max="each.of"
						:aria-label="`Uploading ${each.name}`"
					/>
					<span
						class="text-sm text-muted"
						data-upload-progress
					>{{ each.started ? `${saySize(each.sent)} of ${saySize(each.of)}` : 'Waiting' }}</span>
				</div>
				<CButton
					look="plain"
					:aria-label="`Cancel uploading ${each.name}`"
					data-upload-cancel
					@click="cancel(each.key)"
				>
					Cancel
				</CButton>
			</li>
		</ul>

		<div
			v-if="mayWrite"
			class="flex flex-wrap items-center gap-2"
		>
			<CButton
				data-attachment-add
				@click="files?.click()"
			>
				Add files
			</CButton>
			<!-- On a phone: straight from the camera. Elsewhere this would only be the same file chooser again. -->
			<CButton
				v-if="hasCamera"
				data-attachment-camera
				@click="camera?.click()"
			>
				Take a photo
			</CButton>
			<input
				ref="files"
				type="file"
				multiple
				class="sr-only"
				tabindex="-1"
				aria-hidden="true"
				data-attachment-files
				@change="chosen"
			>
			<input
				ref="camera"
				type="file"
				accept="image/*"
				capture="environment"
				class="sr-only"
				tabindex="-1"
				aria-hidden="true"
				@change="chosen"
			>
			<span class="text-sm text-muted">
				Or drop files on the task, or paste one.
				<template v-if="limit !== null">Up to {{ saySize(limit) }} each.</template>
			</span>
		</div>

		<!-- Made only while a picture is shown large. -->
		<CDialog
			v-if="large"
			v-model:open="isLarge"
			:title="large.name"
		>
			<div
				class="flex min-h-40 items-center justify-center"
				data-attachment-large
			>
				<AttachmentThumb
					:task="task"
					:attachment="large.id"
					size="xl"
					:alt="large.name"
				/>
			</div>
			<template #actions>
				<CButton
					:busy="downloading === large.id"
					@click="download(large.id, large.name)"
				>
					Download the original
				</CButton>
			</template>
		</CDialog>
	</section>
</template>

<script setup lang="ts">
import {computed, nextTick, ref, useId, useTemplateRef, watch} from 'vue'
import {isPicture, limitBytes, saySize} from '@/attachments/size'
import {sayProblem} from '@/client/problem'
import {Refused, useAttachmentChanges, useAttachments} from '@/client/queries/attachments'
import {useServerInfo} from '@/client/queries/info'
import AttachmentThumb from '@/components/tasks/panel/AttachmentThumb.vue'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CloseIcon from '@/components/ui/CloseIcon.vue'
import {useToasts} from '@/components/ui/toasts'

/**
 * A task's files and photos. Pictures show small and open large; any
 * file is downloaded. Someone who may change the task adds files (by
 * choosing them, from a phone's camera, or dropped or pasted, which the
 * panel hands on through `add`) and removes them. A file over the
 * server's limit is turned down here, before any of it is sent.
 */
const props = defineProps<{
	/** The task's id. */
	task: number
	/** Whether the person may change the task, which is what adding and removing take. */
	mayWrite: boolean
	/** Files are held over the task, about to be dropped. */
	dropping?: boolean
}>()

const uid = useId()
const root = useTemplateRef<HTMLElement>('root')
const files = useTemplateRef<HTMLInputElement>('files')
const camera = useTemplateRef<HTMLInputElement>('camera')
const toasts = useToasts()
const info = useServerInfo()
const changes = useAttachmentChanges()

// Shown unless the server says it has them turned off. Not before it has
// answered: a server that has them off isn't asked for them. One that
// couldn't be asked is taken to have them.
const enabled = computed(() => info.data.value ? info.data.value.task_attachments_enabled !== false : info.isError.value)
const attachments = useAttachments(() => props.task, enabled)
/** The most bytes a file may have; null while the server hasn't said, and then the server is left to refuse. */
const limit = computed(() => limitBytes(info.data.value?.max_file_size))
// A camera to take a photo with is what a phone or a tablet has: something touched, not pointed at.
const hasCamera = typeof window !== 'undefined' && window.matchMedia?.('(pointer: coarse)').matches === true

const shown = computed(() => (attachments.data.value ?? []).map(each => {
	const who = each.created_by?.name || each.created_by?.username
	const size = each.file?.size
	return {
		id: each.id,
		name: each.file?.name || 'A file without a name',
		picture: isPicture(each.file?.mime),
		facts: [size === undefined ? '' : saySize(size), who ? `added by ${who}` : ''].filter(Boolean).join(' · '),
	}
}))

/** The keyboard goes to what took the place of the button it was on, which is gone. */
async function focusOn(selector: string): Promise<void> {
	await nextTick()
	root.value?.querySelector<HTMLElement>(selector)?.focus()
}

// A picture, large.

const large = ref<{id: number, name: string} | null>(null)
const isLarge = computed({
	get: () => large.value !== null,
	set: open => {
		if (!open) {
			large.value = null
		}
	},
})

// Adding. Each file is a request of its own, one after the other: a
// server that keeps its data in one file (SQLite) can't take two at once,
// and turns one of them down.

interface Sending {
	key: number
	task: number
	name: string
	file: File
	sent: number
	of: number
	started: boolean
	stop: AbortController
}

const AT_ONCE = 1
let keys = 0
const queue = ref<Sending[]>([])
/** What is on its way for this task: another task's uploads go on, and are shown with it. */
const sending = computed(() => queue.value.filter(each => each.task === props.task))

/** Takes files to add. One over the limit isn't sent at all: the limit is said, with the file's size. */
function add(given: Iterable<File>): void {
	if (!props.mayWrite || !enabled.value) {
		return
	}
	for (const file of given) {
		if (limit.value !== null && file.size > limit.value) {
			toasts.show(`${file.name} is too large: ${overBy(file.size, limit.value)}. A file can be up to ${saySize(limit.value)}.`, {problem: true})
			continue
		}
		queue.value.push({key: ++keys, task: props.task, name: file.name, file, sent: 0, of: file.size, started: false, stop: new AbortController()})
	}
	next()
}

/** A size that is over the limit, said so that it doesn't read the same as the limit. */
function overBy(size: number, most: number): string {
	return saySize(size) === saySize(most) ? `a little over ${saySize(most)}` : saySize(size)
}

function next(): void {
	for (const each of queue.value) {
		if (queue.value.filter(one => one.started).length >= AT_ONCE) {
			return
		}
		if (!each.started) {
			each.started = true
			void send(each)
		}
	}
}

async function send(each: Sending): Promise<void> {
	try {
		await changes.upload(each.task, each.file, (sent, of) => {
			each.sent = sent
			each.of = of
		}, each.stop.signal)
	} catch (error) {
		// Cancelled by the person: nothing to say.
		if (!each.stop.signal.aborted) {
			toasts.show(sayRefused(each, error), {problem: true})
		}
	} finally {
		queue.value = queue.value.filter(one => one.key !== each.key)
		next()
	}
}

function sayRefused(each: Sending, error: unknown): string {
	if (error instanceof Refused) {
		// The server's own words for this name a limit of 0 bytes: ours are said.
		return error.tooLarge
			? `${each.name} is ${saySize(each.file.size)}, which is more than this server takes${limit.value === null ? '' : ` (${saySize(limit.value)})`}.`
			: `${each.name} couldn't be added. ${error.message}`.trim()
	}
	return `${each.name} couldn't be added. ${sayProblem(error, '')}`.trim()
}

function cancel(key: number): void {
	const each = queue.value.find(one => one.key === key)
	each?.stop.abort()
	// One that hadn't begun is simply not sent.
	if (each && !each.started) {
		queue.value = queue.value.filter(one => one.key !== key)
	}
	void focusOn('[data-attachment-add]')
}

function chosen(event: Event): void {
	const field = event.target as HTMLInputElement
	add([...field.files ?? []])
	// The same file can be chosen again.
	field.value = ''
}

// Getting a file. Its bytes come with the person's sign-in, and are handed to the browser to save.

const downloading = ref<number | null>(null)

async function download(id: number, name: string): Promise<void> {
	downloading.value = id
	try {
		const address = URL.createObjectURL(await changes.file(props.task, id))
		const link = document.createElement('a')
		link.href = address
		link.download = name
		link.click()
		// Given back once the browser has had the time to begin saving it.
		setTimeout(() => URL.revokeObjectURL(address), 60_000)
	} catch (error) {
		toasts.show(sayProblem(error, `${name} couldn't be downloaded.`), {problem: true})
	} finally {
		if (downloading.value === id) {
			downloading.value = null
		}
	}
}

// Removing: asked once more, as it can't be undone.

const removing = ref<number | null>(null)
const busyRemoving = ref(false)

function askRemove(id: number): void {
	removing.value = id
	void focusOn(`[data-attachment="${id}"] [data-attachment-remove-yes]`)
}

function keep(id: number): void {
	removing.value = null
	void focusOn(`[data-attachment="${id}"] [data-attachment-remove]`)
}

async function remove(id: number): Promise<void> {
	busyRemoving.value = true
	try {
		await changes.remove(props.task, id)
		removing.value = null
		void focusOn('h3')
	} catch (error) {
		toasts.show(sayProblem(error, 'The attachment couldn\'t be removed.'), {problem: true})
	} finally {
		busyRemoving.value = false
	}
}

// Another task in the same panel: nothing half-asked is carried over. Its uploads go on.
watch(() => props.task, () => {
	large.value = null
	removing.value = null
})

defineExpose({add})
</script>
