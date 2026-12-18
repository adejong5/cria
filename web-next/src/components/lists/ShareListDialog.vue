<template>
	<CDialog
		v-model:open="open"
		:title="mayShare ? `Share “${list?.title ?? ''}”` : `Who “${list?.title ?? ''}” is shared with`"
	>
		<div class="flex flex-col gap-5">
			<p
				v-if="loadProblem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ loadProblem }}
			</p>

			<section
				class="flex flex-col gap-1"
				:aria-labelledby="id + '-people'"
			>
				<h3
					:id="id + '-people'"
					class="text-sm font-medium"
				>
					People
				</h3>
				<ul class="flex flex-col">
					<li
						v-if="list?.owner"
						class="flex min-h-tap items-center gap-2"
					>
						<span class="min-w-0 flex-1 truncate">{{ nameOf(list.owner) }}</span>
						<span class="shrink-0 text-sm text-muted">Owner</span>
					</li>
					<!-- A row is changed by the person's username: without one, there is nothing to tell the server. -->
					<ShareRow
						v-for="person in people.data.value ?? []"
						:key="person.username"
						:name="nameOf(person)"
						:right="person.permission"
						:may-change="mayShare && !!person.username"
						:busy="busy"
						@change="change({list: list!.id, person: person.username!, right: $event}, nameOf(person))"
						@stop="stop({list: list!.id, person: person.username!}, nameOf(person))"
					/>
				</ul>
				<p
					v-if="people.isSuccess.value && !people.data.value?.length && !mayShare"
					class="text-sm text-muted"
				>
					No one else, by name.
				</p>
			</section>

			<section
				v-if="teams.data.value?.length"
				class="flex flex-col gap-1"
				:aria-labelledby="id + '-teams'"
			>
				<h3
					:id="id + '-teams'"
					class="text-sm font-medium"
				>
					Teams
				</h3>
				<ul class="flex flex-col">
					<ShareRow
						v-for="shared in teams.data.value"
						:key="shared.id"
						:name="teamName(shared)"
						:spoken="teamSpoken(shared)"
						:right="shared.permission"
						:may-change="mayShare && shared.id !== undefined"
						:busy="busy"
						@change="change({list: list!.id, team: shared.id!, right: $event}, teamSpoken(shared))"
						@stop="stop({list: list!.id, team: shared.id!}, teamSpoken(shared))"
					/>
				</ul>
			</section>

			<p
				v-if="!mayShare"
				class="text-sm text-muted"
			>
				Only someone who can manage this list changes who it is shared with.
			</p>

			<section
				v-else
				class="flex flex-col gap-3 border-t border-border pt-4"
				:aria-labelledby="id + '-add'"
			>
				<h3
					:id="id + '-add'"
					class="text-sm font-medium"
				>
					Share with someone else
				</h3>
				<div class="flex flex-col gap-1">
					<label
						:for="id + '-right'"
						class="text-sm font-medium"
					>They</label>
					<select
						:id="id + '-right'"
						v-model.number="right"
						class="min-h-tap rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						:aria-describedby="id + '-means'"
					>
						<option
							v-for="each in rights"
							:key="each.value"
							:value="each.value"
						>
							{{ each.label.toLowerCase() }}
						</option>
					</select>
					<p
						:id="id + '-means'"
						class="text-sm text-muted"
					>
						{{ rights.find(each => each.value === right)?.means }}
					</p>
				</div>

				<CTextField
					v-model="letters"
					label="A person"
					type="search"
					autocomplete="off"
					hint="Their username, name or email address."
				/>
				<ul
					v-if="found.length"
					class="flex flex-col"
					aria-label="People found"
				>
					<li
						v-for="person in found"
						:key="person.username"
					>
						<button
							type="button"
							class="flex min-h-tap w-full cursor-pointer items-center gap-2 rounded-card px-2 text-left hover:bg-primary-soft disabled:cursor-default disabled:opacity-50"
							:disabled="busy"
							@click="addPerson(person)"
						>
							<span class="min-w-0 flex-1 truncate">{{ nameOf(person) }}</span>
							<span class="shrink-0 text-sm text-primary-text">Share</span>
						</button>
					</li>
				</ul>
				<p
					v-else-if="findProblem"
					class="text-sm text-danger"
					role="alert"
				>
					{{ findProblem }}
				</p>
				<p
					v-else-if="searched"
					class="text-sm text-muted"
					role="status"
				>
					No one found. Someone who isn't shown by name is found by their whole username or email address.
				</p>

				<p
					v-if="teamsProblem"
					class="text-sm text-danger"
					role="alert"
				>
					{{ teamsProblem }}
				</p>
				<div
					v-else-if="otherTeams.length"
					class="flex flex-col gap-1"
				>
					<label
						:for="id + '-team'"
						class="text-sm font-medium"
					>A team</label>
					<div class="flex gap-2">
						<select
							:id="id + '-team'"
							v-model="team"
							class="min-h-tap min-w-0 flex-1 rounded-control border border-border-strong bg-surface px-3 text-base text-text"
						>
							<option :value="null">
								Choose a team
							</option>
							<option
								v-for="each in otherTeams"
								:key="each.id"
								:value="each.id"
							>
								{{ each.name }}
							</option>
						</select>
						<CButton
							:disabled="team === null || busy"
							@click="addTeam"
						>
							Share
						</CButton>
					</div>
				</div>
			</section>

			<p
				v-if="problem"
				class="text-sm text-danger"
				role="alert"
			>
				{{ problem }}
			</p>
			<!-- For a screen reader: what was just changed. -->
			<p
				class="sr-only"
				aria-live="polite"
			>
				{{ said }}
			</p>
		</div>

		<template #actions>
			<CButton
				look="primary"
				@click="open = false"
			>
				Done
			</CButton>
		</template>
	</CDialog>
</template>

<script setup lang="ts">
import {computed, onScopeDispose, ref, useId, watch} from 'vue'
import CButton from '@/components/ui/CButton.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CTextField from '@/components/ui/CTextField.vue'
import ShareRow from '@/components/lists/ShareRow.vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {CAN_ADMIN} from '@/client/queries/lists'
import {SEARCH_FROM, type Share, type Unshare, useChangeShare, useFindPeople, useShare, useSharedPeople, useSharedTeams, useTeams, useUnshare} from '@/client/queries/sharing'
import {DEFAULT_RIGHT, type Right, rightLabel, rights} from '@/lists/rights'
import type {List} from '@/lists/tree'

// Who a list is shared with, and for someone who manages it, sharing it:
// with people and with teams, each to view, to edit or to manage.

const props = defineProps<{
	list: List | undefined
}>()

const open = defineModel<boolean>('open', {default: false})

const id = useId()
const {user} = useSession()

/** The list whose shares are asked for: none while the dialog is shut. */
const shown = computed(() => open.value ? props.list?.id : undefined)
const mayShare = computed(() => (props.list?.max_permission ?? 0) >= CAN_ADMIN)

const people = useSharedPeople(shown)
const teams = useSharedTeams(shown)
const myTeams = useTeams(() => open.value && mayShare.value)

const share = useShare()
const changeShare = useChangeShare()
const unshare = useUnshare()
const busy = computed(() => share.isPending.value || changeShare.isPending.value || unshare.isPending.value)

const right = ref<Right>(DEFAULT_RIGHT)
const letters = ref('')
const team = ref<number | null>(null)
const problem = ref('')
const said = ref('')

watch(open, isOpen => {
	if (isOpen) {
		right.value = DEFAULT_RIGHT
		letters.value = ''
		team.value = null
		problem.value = ''
		said.value = ''
	}
})

const loadProblem = computed(() => {
	const error = people.error.value ?? teams.error.value
	return error ? sayProblem(error, 'Who the list is shared with couldn\'t be loaded.') : ''
})

// What is typed is asked for a moment after the last letter, not with each.
const asked = ref('')
let waiting: ReturnType<typeof setTimeout> | undefined

watch(letters, now => {
	clearTimeout(waiting)
	if (now.trim().length < SEARCH_FROM) {
		asked.value = ''
		return
	}
	waiting = setTimeout(() => {
		asked.value = now
	}, 250)
})

// Nothing is asked for on behalf of a dialog that is gone.
onScopeDispose(() => clearTimeout(waiting))

const finding = useFindPeople(asked)

/** The people found, without those who have the list already. */
const found = computed(() => {
	if (asked.value === '') {
		return []
	}
	const have = new Set([
		props.list?.owner?.username,
		user.value?.username,
		...(people.data.value ?? []).map(person => person.username),
	])
	return (finding.data.value ?? []).filter(person => person.username && !have.has(person.username))
})

// A search or the teams that couldn't be loaded aren't "no one" and "no teams": each says so.
const findProblem = computed(() => asked.value !== '' && finding.error.value ? sayProblem(finding.error.value, 'People couldn\'t be searched for.') : '')
const teamsProblem = computed(() => myTeams.error.value ? sayProblem(myTeams.error.value, 'Your teams couldn\'t be loaded.') : '')

const searched = computed(() => asked.value !== '' && asked.value === letters.value && finding.isSuccess.value && !found.value.length)

const otherTeams = computed(() => {
	const have = new Set((teams.data.value ?? []).map(each => each.id))
	return (myTeams.data.value ?? []).filter(each => each.id !== undefined && !have.has(each.id))
})

/** A team's name. The server keeps it from someone who isn't in the team: they still see that a team has the list. */
function teamName(of: {name?: string}): string {
	return of.name || 'A team you aren\'t in'
}

/** A team as it is named in a sentence. */
function teamSpoken(of: {name?: string}): string {
	return of.name ? `the team ${of.name}` : 'a team you aren\'t in'
}

function nameOf(person: {name?: string, username?: string}): string {
	return person.name ? `${person.name} (${person.username ?? ''})` : person.username ?? ''
}

/** Shares the list, and says whether that worked: what was chosen is kept for another try when it didn't. */
async function add(with_: Share, name: string): Promise<boolean> {
	problem.value = ''
	try {
		await share.mutateAsync(with_)
		said.value = `Shared with ${name}.`
		return true
	} catch (error) {
		problem.value = sayProblem(error, `The list couldn't be shared with ${name}.`)
		return false
	}
}

async function addPerson(person: {name?: string, username?: string}): Promise<void> {
	if (props.list && person.username && await add({list: props.list.id, person: person.username, right: right.value}, nameOf(person))) {
		// Ready for the next person.
		letters.value = ''
	}
}

async function addTeam(): Promise<void> {
	const chosen = otherTeams.value.find(each => each.id === team.value)
	if (!props.list || !chosen?.id) {
		return
	}
	if (await add({list: props.list.id, team: chosen.id, right: right.value}, `the team ${chosen.name ?? ''}`)) {
		team.value = null
	}
}

async function change(to: Share, name: string): Promise<void> {
	problem.value = ''
	try {
		await changeShare.mutateAsync(to)
		said.value = `${name}: ${rightLabel(to.right).toLowerCase()}.`
	} catch (error) {
		problem.value = sayProblem(error, `That couldn't be changed for ${name}.`)
	}
}

async function stop(with_: Unshare, name: string): Promise<void> {
	problem.value = ''
	try {
		await unshare.mutateAsync(with_)
		said.value = `No longer shared with ${name}.`
	} catch (error) {
		problem.value = sayProblem(error, `Sharing with ${name} couldn't be stopped.`)
	}
}
</script>
