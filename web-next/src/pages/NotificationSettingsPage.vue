<template>
	<section class="mx-auto flex max-w-xl flex-col gap-6 px-6 py-10">
		<header class="flex flex-col gap-1">
			<h1 class="text-2xl font-semibold">
				Notification settings
			</h1>
			<RouterLink
				:to="{name: 'notifications'}"
				class="self-start text-primary-text hover:underline"
			>
				To your notifications
			</RouterLink>
		</header>

		<p
			v-if="key.isPending.value"
			class="text-muted"
			role="status"
		>
			Loading…
		</p>
		<p
			v-else-if="key.isLoadingError.value"
			class="flex flex-wrap items-center gap-3 text-danger"
			role="alert"
		>
			{{ sayProblem(key.error.value, 'The notification settings couldn\'t be loaded.') }}
			<CButton
				:busy="key.isFetching.value"
				@click="key.refetch()"
			>
				Try again
			</CButton>
		</p>
		<p
			v-else-if="!key.data.value?.enabled"
			data-unconfigured
		>
			{{ words.notSetUp }}
		</p>
		<template v-else>
			<!-- This browser. -->
			<section
				class="flex flex-col gap-3"
				:aria-labelledby="id + '-here'"
			>
				<h2
					:id="id + '-here'"
					class="text-base font-semibold"
				>
					{{ words.here }}
				</h2>
				<p
					v-if="support === 'insecure'"
					data-insecure
				>
					Browsers allow push notifications only on a site served over https. This one isn't, so they can't be turned on here.
				</p>
				<p
					v-else-if="support === 'unsupported'"
					data-unsupported
				>
					{{ words.unsupported }}
				</p>
				<template v-else>
					<p
						v-if="onHere"
						role="status"
						data-on
					>
						{{ words.on }}
					</p>
					<p
						v-else-if="allowed === 'denied'"
						class="rounded-card border border-border px-4 py-3"
						data-denied
					>
						{{ words.denied }}
					</p>
					<p
						v-else
						class="text-muted"
					>
						{{ words.offer }}
					</p>
					<p
						v-if="notTurned"
						class="text-danger"
						role="alert"
						data-not-turned
					>
						{{ notTurned }}
					</p>
					<div class="flex flex-wrap gap-3">
						<CButton
							v-if="!onHere"
							look="primary"
							:busy="turnOn.isPending.value"
							:disabled="!user"
							data-turn-on
							@click="on"
						>
							Turn on notifications
						</CButton>
						<CButton
							v-else
							:busy="remove.isPending.value"
							data-turn-off
							@click="off"
						>
							{{ words.turnOff }}
						</CButton>
					</div>
				</template>
			</section>

			<!-- Every browser that gets them. -->
			<section
				class="flex flex-col gap-2"
				:aria-labelledby="id + '-browsers'"
			>
				<h2
					:id="id + '-browsers'"
					class="text-base font-semibold"
				>
					Subscribed browsers
				</h2>
				<p
					v-if="subscriptions.isPending.value"
					class="text-muted"
					role="status"
				>
					Loading…
				</p>
				<p
					v-else-if="subscriptions.isLoadingError.value"
					class="text-danger"
					role="alert"
				>
					{{ sayProblem(subscriptions.error.value, 'The subscribed browsers couldn\'t be loaded.') }}
				</p>
				<p
					v-else-if="browsers.length === 0"
					class="text-muted"
					data-no-browsers
				>
					None yet. A browser stays subscribed for as long as it is signed in.
				</p>
				<ul
					v-else
					class="flex flex-col"
					data-browsers
				>
					<li
						v-for="browser in browsers"
						:key="browser.id"
						class="flex items-center gap-3 border-b border-border py-2"
						:data-browser="browser.id"
					>
						<div class="flex min-w-0 flex-1 flex-col">
							<span class="break-words">
								{{ browser.label || 'A browser' }}
								<span
									v-if="browser.here"
									class="text-sm text-muted"
								>({{ words.thisOne }})</span>
							</span>
							<span class="text-sm text-muted">{{ browser.since }}</span>
						</div>
						<CButton
							look="plain"
							:aria-label="`Remove ${browser.label || 'a browser'}`"
							:busy="remove.isPending.value && remove.variables.value?.id === browser.id"
							data-remove
							@click="drop(browser)"
						>
							Remove
						</CButton>
					</li>
				</ul>
				<p
					v-if="notRemoved"
					class="text-danger"
					role="alert"
				>
					{{ notRemoved }}
				</p>
				<div
					v-if="browsers.length > 0"
					class="flex flex-wrap items-center gap-3 pt-2"
				>
					<CButton
						:busy="test.isPending.value"
						data-test
						@click="send"
					>
						Send a test
					</CButton>
					<p
						v-if="tested"
						:class="tested.good ? '' : 'text-danger'"
						:role="tested.good ? 'status' : 'alert'"
						data-tested
					>
						{{ tested.text }}
					</p>
				</div>
			</section>
		</template>

		<!-- Which kinds are pushed: the person's choice, for all their browsers. -->
		<p
			v-if="pushKinds.isLoadingError.value"
			class="flex flex-wrap items-center gap-3 text-danger"
			role="alert"
			data-no-kinds
		>
			{{ sayProblem(pushKinds.error.value, 'What you are notified about couldn\'t be loaded.') }}
			<CButton
				:busy="pushKinds.isFetching.value"
				@click="pushKinds.refetch()"
			>
				Try again
			</CButton>
		</p>
		<section
			v-else-if="kinds.length > 0"
			class="flex flex-col gap-2"
			:aria-labelledby="id + '-kinds'"
		>
			<h2
				:id="id + '-kinds'"
				class="text-base font-semibold"
			>
				What to be notified about
			</h2>
			<p class="text-sm text-muted">
				For all your browsers. A kind that is turned off still shows in your notifications in the app; only its push stops.
			</p>
			<ul
				class="flex flex-col"
				data-kinds
			>
				<li
					v-for="kind in kinds"
					:key="kind.type"
					class="border-b border-border"
				>
					<label class="flex min-h-tap cursor-pointer items-center gap-3 py-1">
						<input
							type="checkbox"
							class="size-5 shrink-0 accent-primary"
							:checked="kind.on"
							:data-kind="kind.type"
							@change="choose(kind.type, ($event.target as HTMLInputElement).checked)"
						>
						<span class="flex min-w-0 flex-col">
							<span class="break-words">{{ kind.name }}</span>
							<span
								v-if="kind.about"
								class="text-sm text-muted"
							>{{ kind.about }}</span>
						</span>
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
	</section>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref, useId} from 'vue'
import {RouterLink} from 'vue-router'
import {useSession} from '@/auth/session'
import {ApiProblem, sayProblem} from '@/client/problem'
import {type Subscription, usePushChanges, usePushHere, usePushKey, usePushKinds, useSubscriptions} from '@/client/queries/notifications'
import CButton from '@/components/ui/CButton.vue'
import {appDevice, NotTurnedOn, permission, pushSupport} from '@/notifications/device'
import {kindsOf} from '@/notifications/text'
import {dayIn, dayLabel} from '@/tasks/days'
import {useNow} from '@/tasks/now'

// Push notifications: this browser on or off, the browsers that are
// subscribed, a test, and which kinds are pushed. When the browser's
// permission is refused, the page says how to allow it later and the
// rest of the app goes on as before.

const id = useId()
const {user} = useSession()
const {zone, today} = useNow()
const key = usePushKey()
const subscriptions = useSubscriptions()
const here = usePushHere()
const pushKinds = usePushKinds()
const {turnOn, remove, test, setKind} = usePushChanges()

const support = pushSupport()
// The Android app says the same things about a phone that a browser's page says about the browser.
const words = appDevice() ? {
	here: 'This phone',
	thisOne: 'this phone',
	notSetUp: 'This server isn\'t set up to send notifications to this app. Whoever runs it can set that up; the Cria documentation says how. Your notifications are still listed in the app.',
	unsupported: 'This build of the app was made without push notifications. Your notifications are still listed in the app.',
	on: 'Notifications are on for this phone.',
	denied: 'Notifications are turned off for Cria in Android\'s settings, so Cria can\'t show any here. Everything else works as before. To allow them later, open Android\'s Settings, then Apps, Cria and Notifications, turn them on, and press the button again.',
	offer: 'Reminders, assignments, comments and mentions can show as notifications on this phone, also while Cria isn\'t open. Android asks you first.',
	turnOff: 'Turn off on this phone',
	unanswered: 'Android\'s question wasn\'t answered, so nothing was turned on. Press the button again to be asked once more.',
	notTurned: 'Notifications couldn\'t be turned on for this phone. Try again.',
} : {
	here: 'This browser',
	thisOne: 'this browser',
	notSetUp: 'This server isn\'t set up to send push notifications. Whoever runs it can set that up; the Cria documentation says how. Your notifications are still listed in the app.',
	unsupported: 'This browser can\'t get push notifications from a website. On an iPhone or iPad, add Cria to the Home Screen first, and open it from there.',
	on: 'Notifications are on in this browser.',
	denied: 'Notifications from this site are blocked in this browser, so Cria can\'t show any here. Everything else works as before. To allow them later, open the site\'s settings from the address bar (the lock or sliders icon beside the address), set Notifications to Allow, and press the button again.',
	offer: 'Reminders, assignments, comments and mentions can show as notifications from this browser, also while Cria isn\'t open. Your browser asks you first.',
	turnOff: 'Turn off in this browser',
	unanswered: 'Your browser\'s question wasn\'t answered, so nothing was turned on. Press the button again to be asked once more.',
	notTurned: 'Notifications couldn\'t be turned on in this browser. Try again.',
}
// The browser's own word, read again when the page is come back to: it is changed in the browser's settings.
const allowed = ref(permission())
function look(): void {
	allowed.value = permission()
	// In the app the answer is the native part's, and is asked for by the
	// refetch: read again once that has it.
	void here.refetch().finally(() => {
		allowed.value = permission()
	})
}
onMounted(() => window.addEventListener('focus', look))
onBeforeUnmount(() => window.removeEventListener('focus', look))

const browsers = computed(() => (subscriptions.data.value ?? []).map(each => {
	const at = each.created ? new Date(each.created) : null
	return {
		...each,
		here: Boolean(here.data.value) && each.endpoint === here.data.value,
		since: at && !Number.isNaN(at.getTime()) ? `Since ${dayLabel(dayIn(at, zone.value), today.value)}` : '',
	}
}))
const onHere = computed(() => browsers.value.some(each => each.here))
const kinds = computed(() => kindsOf(pushKinds.data.value ?? {}))

const notTurned = ref('')
async function on(): Promise<void> {
	notTurned.value = ''
	if (!user.value?.id) {
		return
	}
	try {
		const how = await turnOn.mutateAsync(user.value.id)
		if (how === 'unanswered') {
			notTurned.value = words.unanswered
		}
	} catch (error) {
		// The app's native part says in its own words what went wrong.
		notTurned.value = error instanceof NotTurnedOn ? error.message : sayProblem(error, words.notTurned)
	} finally {
		allowed.value = permission()
	}
}

const notRemoved = ref('')
async function drop(browser: Subscription): Promise<void> {
	notRemoved.value = ''
	try {
		await remove.mutateAsync(browser)
	} catch (error) {
		notRemoved.value = sayProblem(error, 'The browser couldn\'t be removed. Try again.')
	}
}
async function off(): Promise<void> {
	const mine = browsers.value.find(each => each.here)
	if (mine) {
		await drop(mine)
	}
}

const tested = ref<{good: boolean, text: string}>()
function browsersCount(count: number): string {
	return count === 1 ? '1 browser' : `${count} browsers`
}
async function send(): Promise<void> {
	tested.value = undefined
	try {
		const {sent = 0, failed = 0, removed = 0} = await test.mutateAsync()
		const parts = [sent > 0 ? `The test was sent to ${browsersCount(sent)}.` : 'The test reached no browser.']
		if (failed > 0) {
			parts.push(`${browsersCount(failed)} couldn't be reached this time.`)
		}
		if (removed > 0) {
			parts.push(`${browsersCount(removed)} no longer took pushes and ${removed === 1 ? 'was' : 'were'} removed.`)
		}
		tested.value = {good: sent > 0 && failed === 0, text: parts.join(' ')}
	} catch (error) {
		tested.value = {
			good: false,
			text: error instanceof ApiProblem && error.status === 429
				? 'Wait a few seconds between tests.'
				: sayProblem(error, 'The test couldn\'t be sent. Try again.'),
		}
	}
}

const notChosen = ref('')
async function choose(type: string, to: boolean): Promise<void> {
	notChosen.value = ''
	try {
		await setKind.mutateAsync({type, on: to})
	} catch (error) {
		notChosen.value = sayProblem(error, 'The choice couldn\'t be saved. Try again.')
	}
}
</script>
