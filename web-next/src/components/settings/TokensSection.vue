<template>
	<SettingsSection
		name="tokens"
		title="Other apps"
		:saved="said"
		:failed="problem"
	>
		<div
			v-if="info.data.value?.caldav_enabled"
			class="flex flex-col gap-3"
			data-caldav
		>
			<h3 class="font-medium">
				Calendar apps (CalDAV)
			</h3>
			<p class="text-sm text-muted">
				A calendar or to-do app signs in with your username, {{ user?.username }}, and one of these tokens as its password, at <code class="break-all">{{ caldavAddress }}</code>.
			</p>
			<p
				v-if="caldav.isPending.value"
				class="text-muted"
				role="status"
			>
				Loading…
			</p>
			<p
				v-else-if="caldav.isError.value"
				class="flex flex-wrap items-center gap-3 text-danger"
				role="alert"
				data-caldav-failed
			>
				{{ sayProblem(caldav.error.value, 'The tokens couldn\'t be loaded.') }}
				<CButton
					:busy="caldav.isFetching.value"
					@click="caldav.refetch()"
				>
					Try again
				</CButton>
			</p>
			<ul
				v-else-if="caldav.data.value?.length"
				class="flex flex-col"
			>
				<li
					v-for="token in caldav.data.value"
					:key="token.id"
					class="flex min-h-tap flex-wrap items-center justify-between gap-3 border-b border-border py-2"
					:data-caldav-token="token.id"
				>
					<span>Made {{ sayWhen(token.created, zone, today) }}</span>
					<CButton
						:busy="caldavChanges.remove.isPending.value && caldavChanges.remove.variables.value === token.id"
						data-remove
						@click="removeCaldav(token.id)"
					>
						Delete
					</CButton>
				</li>
			</ul>
			<p
				v-if="madeCaldav"
				class="flex flex-col gap-1 rounded-card border border-border bg-surface p-3"
				role="status"
				data-caldav-made
			>
				<span>The new token. Copy it now: it isn't shown again.</span>
				<code class="break-all">{{ madeCaldav }}</code>
			</p>
			<CButton
				class="self-start"
				:busy="caldavChanges.create.isPending.value"
				data-caldav-create
				@click="createCaldav"
			>
				Make a token
			</CButton>
		</div>

		<div
			class="flex flex-col gap-3"
			data-api
		>
			<h3 class="font-medium">
				API tokens
			</h3>
			<p class="text-sm text-muted">
				For programs that work with your tasks through the API: a home automation, a script. A token can do what you allow it here, as you, until it expires.
			</p>
			<p
				v-if="tokens.isError.value"
				class="flex flex-wrap items-center gap-3 text-danger"
				role="alert"
			>
				{{ sayProblem(tokens.error.value, 'The tokens couldn\'t be loaded.') }}
				<CButton
					:busy="tokens.isFetching.value"
					@click="tokens.refetch()"
				>
					Try again
				</CButton>
			</p>
			<ul
				v-else-if="tokens.data.value?.length"
				class="flex flex-col"
			>
				<li
					v-for="token in tokens.data.value"
					:key="token.id"
					class="flex min-h-tap flex-wrap items-center justify-between gap-3 border-b border-border py-2"
					:data-api-token="token.id"
				>
					<span class="flex min-w-0 flex-col">
						<span class="break-words">{{ token.title }}</span>
						<span class="text-sm text-muted">{{ areasOf(token.permissions) }} · {{ expiryOf(token.expires_at) }}</span>
					</span>
					<CButton
						:busy="apiChanges.remove.isPending.value && apiChanges.remove.variables.value === token.id"
						data-remove
						@click="removeApi(token.id, token.title ?? '')"
					>
						Delete
					</CButton>
				</li>
			</ul>
			<p
				v-if="madeApi"
				class="flex flex-col gap-1 rounded-card border border-border bg-surface p-3"
				role="status"
				data-api-made
			>
				<span>The new token. Copy it now: it isn't shown again.</span>
				<code class="break-all">{{ madeApi }}</code>
			</p>
			<CButton
				v-if="!adding"
				class="self-start"
				data-api-add
				@click="adding = true"
			>
				Make a token
			</CButton>
			<form
				v-else
				class="flex flex-col gap-3 rounded-card border border-border p-3"
				data-api-form
				@submit.prevent="createApi"
			>
				<CTextField
					v-model="title"
					label="What it is for"
					required
				/>
				<SelectField
					v-model="lasts"
					label="Works for"
					:options="LASTS"
				/>
				<SelectField
					v-model="may"
					label="It may"
					:options="MAYS"
					:hint="may === 'read' ? 'It can look at what is in the areas below, and change nothing.' : 'It can do everything you can in the areas below: add, change and delete.'"
					data-may
				/>
				<fieldset class="flex flex-col">
					<legend class="text-sm font-medium">
						What it may work with
					</legend>
					<p
						v-if="routes.isPending.value"
						class="text-muted"
						role="status"
					>
						Loading…
					</p>
					<p
						v-else-if="routes.isError.value"
						class="flex flex-wrap items-center gap-3 text-danger"
						role="alert"
					>
						{{ sayProblem(routes.error.value, 'What a token can be allowed couldn\'t be loaded.') }}
						<CButton
							:busy="routes.isFetching.value"
							@click="routes.refetch()"
						>
							Try again
						</CButton>
					</p>
					<div
						v-else
						class="grid sm:grid-cols-2"
					>
						<CheckField
							v-for="area in areas"
							:key="area"
							:label="sayArea(area)"
							:model-value="allowed.has(area)"
							:data-area="area"
							@update:model-value="allow(area, $event)"
						/>
					</div>
				</fieldset>
				<p
					v-if="formProblem"
					class="text-danger"
					role="alert"
				>
					{{ formProblem }}
				</p>
				<div class="flex flex-wrap gap-3">
					<CButton
						type="submit"
						look="primary"
						:busy="apiChanges.create.isPending.value"
					>
						Make the token
					</CButton>
					<CButton @click="closeForm">
						Cancel
					</CButton>
				</div>
			</form>
		</div>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useSession} from '@/auth/session'
import {apiOrigin} from '@/client/apiUrl'
import {knownOrigin} from '@/app/server'
import {sayProblem} from '@/client/problem'
import {useServerInfo} from '@/client/queries/info'
import {useApiRoutes, useApiTokenChanges, useApiTokens, useCaldavTokenChanges, useCaldavTokens} from '@/client/queries/settings'
import CheckField from '@/components/settings/CheckField.vue'
import SelectField from '@/components/settings/SelectField.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {useAttempt} from '@/settings/attempt'
import {sayWhen} from '@/settings/when'
import {addDays, dateLabel, dayIn, startOfDay} from '@/tasks/days'
import {useClock, useNow} from '@/tasks/now'

// What other programs sign in with: calendar apps over CalDAV, and anything else over the API.

const {user} = useSession()
const info = useServerInfo()
const {zone, today} = useNow()
const clock = useClock()
const {attempt, said, problem} = useAttempt()

const caldavAddress = computed(() => `${apiOrigin(knownOrigin(), window.location.origin)}/dav/principals/${user.value?.username ?? ''}/`)
const caldav = useCaldavTokens(() => info.data.value?.caldav_enabled === true)
const caldavChanges = useCaldavTokenChanges()
const madeCaldav = ref('')

async function createCaldav(): Promise<void> {
	madeCaldav.value = ''
	await attempt('', 'The token couldn\'t be made. Try again.', async () => {
		madeCaldav.value = (await caldavChanges.create.mutateAsync()).token ?? ''
	})
}

function removeCaldav(id: number | undefined): void {
	if (id !== undefined) {
		void attempt('The token is deleted. An app that used it can no longer sign in.', 'The token couldn\'t be deleted. Try again.', () => caldavChanges.remove.mutateAsync(id))
	}
}

const tokens = useApiTokens()
const apiChanges = useApiTokenChanges()
const adding = ref(false)
const routes = useApiRoutes(() => adding.value)
const title = ref('')
const LASTS = [
	{value: '30', label: '30 days'},
	{value: '90', label: '90 days'},
	{value: '365', label: 'A year'},
] as const
const lasts = ref('90')
const MAYS = [
	{value: 'read', label: 'Read only'},
	{value: 'all', label: 'Read and change'},
] as const
/** Reading only, unless more is asked for: a token that leaks can then do no harm to the tasks. */
const may = ref('read')
const allowed = ref(new Set<string>())
const formProblem = ref('')
const madeApi = ref('')

const areas = computed(() => Object.keys(routes.data.value ?? {}).sort())

/** An area as the API names it, made readable: "tasks_attachments" is "Tasks attachments". */
function sayArea(area: string): string {
	const words = area.replaceAll('_', ' ')
	return words.charAt(0).toUpperCase() + words.slice(1)
}

function allow(area: string, on: boolean): void {
	const next = new Set(allowed.value)
	if (on) {
		next.add(area)
	} else {
		next.delete(area)
	}
	allowed.value = next
}

function areasOf(permissions: Record<string, string[] | null> | undefined): string {
	const names = Object.keys(permissions ?? {}).sort().map(sayArea)
	return names.length ? names.join(', ') : 'Nothing allowed'
}

function expiryOf(at: string | undefined): string {
	const when = at ? new Date(at) : null
	if (when === null || Number.isNaN(when.getTime())) {
		return ''
	}
	// The last day it works on, as the person counts days: it stops when the next one begins.
	return when.getTime() < clock.value.getTime() ? 'Expired' : `Works through ${dateLabel(dayIn(new Date(when.getTime() - 1), zone.value), today.value)}`
}

/** Closes the form as it was before anything was entered: opened again, it starts anew. */
function closeForm(): void {
	adding.value = false
	title.value = ''
	lasts.value = '90'
	allowed.value = new Set()
	may.value = 'read'
	formProblem.value = ''
}

async function createApi(): Promise<void> {
	formProblem.value = ''
	if (allowed.value.size === 0) {
		formProblem.value = 'Choose at least one thing the token may work with.'
		return
	}
	// In the areas chosen: everything that can be done there, or only what reads (a GET changes nothing).
	const permissions = Object.fromEntries([...allowed.value].map(area => [area, Object.entries(routes.data.value?.[area] ?? {})
		.filter(([, route]) => may.value === 'all' || route.method === 'GET')
		.map(([name]) => name)]))
	const nothing = Object.entries(permissions).filter(([, names]) => names.length === 0).map(([area]) => sayArea(area))
	if (nothing.length > 0) {
		formProblem.value = `There is nothing to read in: ${nothing.join(', ')}. Leave that out, or choose "Read and change".`
		return
	}
	// To the end of the day that many days on, as the person counts days.
	const expires = startOfDay(addDays(today.value, Number(lasts.value) + 1), zone.value).toISOString()
	madeApi.value = ''
	try {
		madeApi.value = (await apiChanges.create.mutateAsync({title: title.value.trim(), expires_at: expires, permissions})).token ?? ''
		closeForm()
		said.value = ''
		problem.value = ''
	} catch (error) {
		formProblem.value = sayProblem(error, 'The token couldn\'t be made. Try again.')
	}
}

function removeApi(id: number | undefined, name: string): void {
	if (id === undefined) {
		return
	}
	void attempt(`"${name}" is deleted. A program that used it can no longer sign in.`, 'The token couldn\'t be deleted. Try again.', () => apiChanges.remove.mutateAsync(id))
}
</script>
