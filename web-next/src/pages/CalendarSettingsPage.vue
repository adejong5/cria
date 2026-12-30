<template>
	<section class="mx-auto flex max-w-xl flex-col gap-5 px-6 py-10">
		<header class="flex flex-col gap-1">
			<h1 class="text-2xl font-semibold">
				Google Calendar
			</h1>
			<RouterLink
				:to="{name: 'calendar'}"
				class="self-start text-primary-text hover:underline"
			>
				To the calendar
			</RouterLink>
		</header>

		<!-- How linking went, said once on coming back from Google. -->
		<p
			v-if="outcome"
			class="rounded-card border px-4 py-3"
			:class="outcome.good ? 'border-border bg-accent-soft' : 'border-danger text-danger'"
			:role="outcome.good ? 'status' : 'alert'"
			data-outcome
		>
			{{ outcome.text }}
		</p>
		<!-- On the server's site, for someone the Android app sent here (app/linking.ts). -->
		<p
			v-if="fromApp"
			class="flex flex-wrap items-center gap-3"
			data-from-app
		>
			<span class="text-sm text-muted">You came here from the Cria app.</span>
			<a
				:href="wayBack"
				class="text-sm font-medium text-primary-text underline"
				data-back-to-app
				@click="freshWayBack"
			>Back to the app</a>
		</p>

		<p
			v-if="google.isPending.value"
			class="text-muted"
			role="status"
		>
			Loading…
		</p>
		<p
			v-else-if="google.isError.value && !google.data.value"
			class="text-danger"
			role="alert"
		>
			{{ sayProblem(google.error.value, 'Your Google link couldn\'t be loaded.') }}
		</p>
		<p
			v-else-if="!status?.configured"
			data-unconfigured
		>
			This server isn't set up to link Google accounts. Whoever runs it can set that up; the Cria documentation says how.
		</p>
		<template v-else>
			<!-- What is linked. -->
			<div
				v-if="status.linked"
				class="flex flex-col gap-3"
				data-linked
			>
				<p>
					Linked to <strong class="break-all">{{ status.email || 'a Google account' }}</strong>.
				</p>
				<p
					v-if="status.needs_relink"
					class="rounded-card border border-danger px-4 py-3 text-danger"
					role="alert"
				>
					Google no longer accepts this link, for example because Cria's access was removed in the Google account. Link it again to see your calendars and keep your tasks' events up to date.
				</p>
			</div>

			<!-- What linking shares, said before it is done, and to read again after. -->
			<div class="flex flex-col gap-2 text-sm text-muted">
				<h2 class="text-base font-semibold text-text">
					What linking does
				</h2>
				<ul class="flex list-disc flex-col gap-1 pl-5">
					<li>Cria reads the events of the calendars you choose to show, and lists your calendars so that you can choose.</li>
					<li>A task of yours with a time gets an event in your own Google calendar. Whoever can see that calendar at Google sees the task's title and notes there.</li>
					<li>When a task with a time is assigned to you, you are invited to its event by the address of your linked Google account. Whoever made the task, the event's other guests and whoever can see the maker's calendar then see that address. Anyone who can add tasks to a list you are in can do this, and you aren't asked each time.</li>
					<li>Unlinking ends Cria's access at Google.</li>
				</ul>
			</div>

			<p
				v-if="failed"
				class="text-danger"
				role="alert"
				data-failed
			>
				{{ failed }}
			</p>
			<div class="flex flex-wrap gap-3">
				<CButton
					:look="status.linked && !status.needs_relink ? 'quiet' : 'primary'"
					:busy="link.isPending.value || leaving"
					data-link
					@click="begin"
				>
					{{ status.linked ? (status.needs_relink ? 'Link again' : 'Link another account') : 'Link a Google account' }}
				</CButton>
				<CButton
					v-if="status.linked"
					data-unlink
					@click="unlinking = true"
				>
					Unlink…
				</CButton>
			</div>
			<p class="text-sm text-muted">
				{{ HOW_LINKING_GOES }}
			</p>

			<!-- Which calendars the week shows. -->
			<section
				v-if="status.linked && !status.needs_relink"
				class="flex flex-col gap-2"
				:aria-labelledby="id + '-shown'"
			>
				<h2
					:id="id + '-shown'"
					class="text-base font-semibold"
				>
					Calendars to show
				</h2>
				<p
					v-if="calendars.isPending.value"
					class="text-muted"
					role="status"
				>
					Asking Google for your calendars…
				</p>
				<p
					v-else-if="calendars.isError.value && !calendars.data.value"
					class="flex flex-wrap items-center gap-3 text-danger"
					role="alert"
				>
					{{ sayGoogleProblem(calendars.error.value, 'Your calendars couldn\'t be loaded.') }}
					<CButton
						:busy="calendars.isFetching.value"
						@click="calendars.refetch()"
					>
						Try again
					</CButton>
				</p>
				<p
					v-else-if="!calendars.data.value?.length"
					class="text-muted"
				>
					The account has no calendars.
				</p>
				<ul
					v-else
					class="flex flex-col"
					data-calendars
				>
					<li
						v-for="calendar in calendars.data.value"
						:key="calendar.id"
						class="border-b border-border"
					>
						<label class="flex min-h-tap cursor-pointer items-center gap-3">
							<input
								type="checkbox"
								class="size-5 accent-primary"
								:checked="calendar.shown === true"
								:data-calendar="calendar.id"
								@change="choose(calendar.id, ($event.target as HTMLInputElement).checked)"
							>
							<span
								class="size-3 shrink-0 rounded-full"
								:class="cssColour(calendar.color) ? '' : 'border border-border-strong'"
								:style="{background: cssColour(calendar.color)}"
								aria-hidden="true"
							/>
							<span class="min-w-0 break-words">{{ calendar.name || calendar.id }}</span>
							<span
								v-if="calendar.primary"
								class="text-sm text-muted"
							>Your own: events for your tasks go here</span>
						</label>
					</li>
				</ul>
				<p
					v-if="notChosen"
					class="text-danger"
					role="alert"
				>
					{{ notChosen }}
				</p>
			</section>
		</template>

		<CDialog
			v-model:open="unlinking"
			title="Unlink your Google account?"
			:stay="unlink.isPending.value"
		>
			<div class="flex flex-col gap-3">
				<p>Your calendars are no longer shown, your choice of calendars is forgotten, and your tasks get no more events. Events that are in your Google calendar stay there.</p>
				<p
					v-if="notUnlinked"
					class="text-sm text-danger"
					role="alert"
				>
					{{ notUnlinked }}
				</p>
			</div>
			<template #actions>
				<CButton @click="unlinking = false">
					Cancel
				</CButton>
				<CButton
					look="danger"
					:busy="unlink.isPending.value"
					data-unlink-go
					@click="end"
				>
					Unlink
				</CButton>
			</template>
		</CDialog>
	</section>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, useId, watch} from 'vue'
import {RouterLink, useRoute, useRouter} from 'vue-router'
import {IN_APP} from '@/app/mode'
import {backToApp, cameFromApp, linkingPage, rememberFromApp} from '@/app/linking'
import {openOutside} from '@/app/outside'
import {serverAddress} from '@/app/server'
import {ApiProblem, sayProblem} from '@/client/problem'
import {sayGoogleProblem, useCalendars, useGoogle, useGoogleChanges, useLinkChecked} from '@/client/queries/calendar'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import {useToasts} from '@/components/ui/toasts'
import {cssColour} from '@/lists/colours'

// The person's Google account: linking it, seeing how the link stands,
// linking again when Google asks, unlinking, and choosing the calendars
// the week shows. Linking leaves the app for Google's consent screen and
// ends back at this page, with `?google=` saying how it went.

const id = useId()
const route = useRoute()
const router = useRouter()
const toasts = useToasts()
const google = useGoogle()
const status = computed(() => google.data.value)
const calendars = useCalendars(() => status.value?.linked === true && !status.value.needs_relink)
const {link, unlink, show, again} = useGoogleChanges()

/** How linking can end, as the server says it in the address. */
const OUTCOMES: Record<string, {good: boolean, text: string}> = {
	linked: {good: true, text: 'Your Google account is linked.'},
	denied: {good: false, text: 'Nothing was linked: Google was told no.'},
	scopes: {good: false, text: 'Nothing was linked: Cria needs both calendar permissions. Link again, and leave both ticked at Google.'},
	expired: {good: false, text: 'Nothing was linked: it took longer than 10 minutes, or ended in another browser. Start again here.'},
	failed: {good: false, text: 'Linking didn\'t work. Try again.'},
}
const outcome = ref<{good: boolean, text: string}>()
// On the server's site: the Android app sent the person here, and they are shown the way back.
if (!IN_APP) {
	rememberFromApp(route.query.from)
}
const fromApp = !IN_APP && cameFromApp()
// The app follows one link once: a tap leaves another link for the next tap.
const wayBack = ref(backToApp())
function freshWayBack(): void {
	wayBack.value = backToApp()
}
const HOW_LINKING_GOES = IN_APP
	? 'Linking happens on your server\'s site, which opens in a browser on top of the app. You may have to sign in there first. Come back here when it is done.'
	: 'Linking opens Google and comes back here. It has to finish within 10 minutes, in this browser.'
// In the Android app: the person went to the server's site to link.
let wentToLink = false
if (IN_APP) {
	// Back from there, the link may be another: asked once, with what
	// hangs on it. Coming back to the app from anywhere else asks nothing.
	const backInApp = () => {
		if (wentToLink && document.visibilityState === 'visible') {
			wentToLink = false
			void again()
		}
	}
	onMounted(() => document.addEventListener('visibilitychange', backInApp))
	onBeforeUnmount(() => document.removeEventListener('visibilitychange', backInApp))
}
onMounted(async () => {
	const how = route.query.google
	if (typeof how !== 'string') {
		return
	}
	outcome.value = OUTCOMES[how] ?? OUTCOMES.failed
	// Said once: not again when the page is loaded again, or come back to.
	await router.replace({name: 'calendar-settings'})
	// The link is not what it was when it was last asked about.
	await again()
})

useLinkChecked(() => calendars.error.value)

const failed = ref('')
// On the way to Google: the button stays busy until the page is left.
const leaving = ref(false)
async function begin(): Promise<void> {
	failed.value = ''
	outcome.value = undefined
	if (IN_APP) {
		// On the server's own site, in a browser: the app can't be told
		// apart from someone else's browser by the server (app/linking.ts).
		wentToLink = true
		openOutside(linkingPage(serverAddress()))
		return
	}
	try {
		const address = await link.mutateAsync()
		leaving.value = true
		window.location.assign(address)
	} catch (error) {
		failed.value = sayProblem(error, 'Linking couldn\'t be started. Try again.')
	}
}

const unlinking = ref(false)
const notUnlinked = ref('')
watch(unlinking, now => {
	if (now) {
		notUnlinked.value = ''
	}
})
async function end(): Promise<void> {
	notUnlinked.value = ''
	try {
		await unlink.mutateAsync()
	} catch (error) {
		// Google has to be told, and couldn't be: the link is kept.
		notUnlinked.value = error instanceof ApiProblem && error.status === 502
			? 'Google couldn\'t be reached to end the link, so it is kept. Try again in a moment.'
			: sayProblem(error, 'The account couldn\'t be unlinked. Try again.')
		return
	}
	unlinking.value = false
	outcome.value = undefined
	toasts.show('Your Google account is unlinked.')
}

const notChosen = ref('')
async function choose(calendar: string, shown: boolean): Promise<void> {
	notChosen.value = ''
	const chosen = new Set((calendars.data.value ?? []).filter(each => each.shown).map(each => each.id))
	if (shown) {
		chosen.add(calendar)
	} else {
		chosen.delete(calendar)
	}
	try {
		await show([...chosen])
	} catch (error) {
		notChosen.value = sayGoogleProblem(error, 'The choice couldn\'t be saved. Try again.')
	}
}
</script>
