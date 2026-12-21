<template>
	<SettingsSection
		name="profile"
		title="Profile"
		:saved="saved || said"
		:failed="failed || problem"
	>
		<form
			class="flex flex-col gap-3"
			data-name-form
			@submit.prevent="saveName"
		>
			<CTextField
				v-model="name"
				label="Name"
				autocomplete="name"
				:hint="`Shown to the people you share lists with. Without one, they see your username, ${user?.username ?? ''}.`"
			/>
			<CButton
				type="submit"
				class="self-start"
				:busy="saving"
				:disabled="name.trim() === (user?.settings?.name ?? '')"
			>
				Save name
			</CButton>
		</form>

		<div class="flex flex-col gap-3">
			<h3 class="font-medium">
				Picture
			</h3>
			<div class="flex flex-wrap items-center gap-4">
				<img
					v-if="picture"
					:src="picture"
					alt="Your picture"
					class="size-16 rounded-full border border-border object-cover"
					data-picture
				>
				<SelectField
					label="Where it comes from"
					:model-value="provider.data.value ?? ''"
					:options="providers"
					:disabled="provider.isPending.value || avatar.from.isPending.value"
					data-picture-from
					@update:model-value="setProvider($event)"
				/>
			</div>
			<div class="flex flex-col gap-1">
				<label
					:for="id + '-file'"
					class="text-sm font-medium"
				>Upload a picture of your own</label>
				<input
					:id="id + '-file'"
					type="file"
					accept="image/*"
					class="max-w-full text-sm"
					:disabled="avatar.upload.isPending.value"
					data-picture-file
					@change="upload"
				>
			</div>
		</div>

		<div
			v-if="user?.is_local_user"
			class="flex flex-col gap-3"
		>
			<h3 class="font-medium">
				Email address
			</h3>
			<p data-email>
				{{ user.email }}
			</p>
			<p
				v-if="user.pending_email"
				class="flex flex-wrap items-center gap-3"
				data-pending-email
			>
				<span>Waiting for {{ user.pending_email }} to be confirmed: open the link in the email sent there.</span>
				<CButton
					:busy="email.cancel.isPending.value"
					@click="cancelEmail"
				>
					Keep the old address
				</CButton>
			</p>
			<form
				class="flex flex-col gap-3"
				data-email-form
				@submit.prevent="changeEmail"
			>
				<CTextField
					v-model="newEmail"
					label="New email address"
					type="email"
					autocomplete="email"
					required
				/>
				<CTextField
					v-model="password"
					label="Your password"
					type="password"
					autocomplete="current-password"
					required
				/>
				<CButton
					type="submit"
					class="self-start"
					:busy="email.change.isPending.value"
				>
					Change email address
				</CButton>
			</form>
		</div>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed, onScopeDispose, ref, useId, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useAvatar, useAvatarChanges, useAvatarProvider, useEmailChanges} from '@/client/queries/settings'
import SelectField from '@/components/settings/SelectField.vue'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {useSaving} from '@/settings/saving'

// Who the person is to others: name, picture, email address.

const id = useId()
const {user} = useSession()
const {change, saved, failed, saving} = useSaving()
/** How the last change went that isn't a general setting. */
const said = ref('')
const problem = ref('')

async function attempt(what: string, fallback: string, work: () => Promise<unknown>): Promise<boolean> {
	said.value = ''
	problem.value = ''
	saved.value = ''
	failed.value = ''
	try {
		await work()
		said.value = what
		return true
	} catch (error) {
		problem.value = sayProblem(error, fallback)
		return false
	}
}

const name = ref(user.value?.settings?.name ?? '')
// As the server has it, once it is known or was saved.
watch(() => user.value?.settings?.name, now => {
	name.value = now ?? ''
})

function saveName(): void {
	said.value = ''
	problem.value = ''
	void change('The name is saved.', {name: name.value.trim()})
}

const PROVIDERS: Record<string, string> = {
	initials: 'Your initials',
	marble: 'A pattern',
	gravatar: 'Gravatar, by your email address',
	upload: 'A picture of your own',
	ldap: 'The directory you sign in with',
	openid: 'The provider you sign in with',
	default: 'None',
}
/** What can be chosen by hand, and whatever is in use. A picture of one's own is chosen by uploading one. */
const CHOSEN = ['initials', 'marble', 'gravatar']

const provider = useAvatarProvider()
const avatar = useAvatarChanges()
const providers = computed(() => [...new Set([provider.data.value ?? '', ...CHOSEN])]
	.filter(each => each !== '')
	.map(each => ({value: each, label: PROVIDERS[each] ?? each})))

const image = useAvatar(() => user.value?.username)
/** An address for the picture's bytes, given back when it is no longer shown. */
const picture = ref('')
watch(() => image.data.value, bytes => {
	if (picture.value) {
		URL.revokeObjectURL(picture.value)
	}
	picture.value = bytes ? URL.createObjectURL(bytes) : ''
}, {immediate: true})
onScopeDispose(() => {
	if (picture.value) {
		URL.revokeObjectURL(picture.value)
	}
})

function setProvider(to: string): void {
	void attempt('The picture is changed.', 'The picture couldn\'t be changed. Try again.', () => avatar.from.mutateAsync(to))
}

async function upload(event: Event): Promise<void> {
	const field = event.target as HTMLInputElement
	const file = field.files?.[0]
	if (file) {
		await attempt('Your picture is uploaded.', 'The picture couldn\'t be uploaded. Try again.', () => avatar.upload.mutateAsync(file))
		// The same file can be chosen again.
		field.value = ''
	}
}

const email = useEmailChanges()
const newEmail = ref('')
const password = ref('')

async function changeEmail(): Promise<void> {
	const done = await attempt(
		'The email address is changed. If this server sends mail, it takes effect once you open the link sent to the new address.',
		'The email address couldn\'t be changed. Try again.',
		() => email.change.mutateAsync({new_email: newEmail.value.trim(), password: password.value}),
	)
	if (done) {
		newEmail.value = ''
		password.value = ''
	}
}

function cancelEmail(): void {
	void attempt('The old email address stays.', 'That couldn\'t be done. Try again.', () => email.cancel.mutateAsync())
}
</script>
