<template>
	<SettingsSection
		name="security"
		title="Signing in"
		:saved="said"
		:failed="problem"
	>
		<p
			v-if="user && !user.is_local_user"
			data-not-local
		>
			You sign in through {{ user.auth_provider || 'another service' }}. Your password and two-factor codes are looked after there.
		</p>
		<template v-else-if="user">
			<form
				class="flex flex-col gap-3"
				data-password-form
				@submit.prevent="changePassword"
			>
				<h3 class="font-medium">
					Password
				</h3>
				<CTextField
					v-model="oldPassword"
					label="Current password"
					type="password"
					autocomplete="current-password"
					required
				/>
				<CTextField
					v-model="newPassword"
					label="New password"
					type="password"
					autocomplete="new-password"
					:error="passwordError"
					hint="A new password signs you out everywhere, here too. Sign in again with it."
					required
				/>
				<CButton
					type="submit"
					class="self-start"
					:busy="password.isPending.value"
				>
					Change password
				</CButton>
			</form>

			<div
				v-if="info.data.value?.totp_enabled"
				class="flex flex-col gap-3"
				data-totp
			>
				<h3 class="font-medium">
					Two-factor codes
				</h3>
				<p
					v-if="totp.isPending.value"
					class="text-muted"
					role="status"
				>
					Loading…
				</p>
				<p
					v-else-if="totp.isError.value"
					class="flex flex-wrap items-center gap-3 text-danger"
					role="alert"
				>
					{{ sayProblem(totp.error.value, 'Whether two-factor codes are on couldn\'t be loaded.') }}
					<CButton
						:busy="totp.isFetching.value"
						@click="totp.refetch()"
					>
						Try again
					</CButton>
				</p>
				<form
					v-else-if="totp.data.value?.enabled"
					class="flex flex-col gap-3"
					data-totp-off-form
					@submit.prevent="turnOff"
				>
					<p data-totp-on>
						On: signing in asks for a code from your authenticator app.
					</p>
					<CTextField
						v-model="totpPassword"
						label="Your password"
						type="password"
						autocomplete="current-password"
						required
					/>
					<CTextField
						v-model="code"
						label="A code from your authenticator app"
						inputmode="numeric"
						autocomplete="one-time-code"
						required
					/>
					<CButton
						type="submit"
						class="self-start"
						:busy="changes.turnOff.isPending.value"
					>
						Turn off two-factor codes
					</CButton>
				</form>
				<form
					v-else-if="totp.data.value?.begun"
					class="flex flex-col gap-3"
					data-totp-confirm-form
					@submit.prevent="confirm"
				>
					<p>Scan this with your authenticator app, or type the key into it. Then enter the code the app shows.</p>
					<img
						v-if="picture"
						:src="picture"
						alt="The picture to scan with your authenticator app"
						class="size-48 self-start border border-border bg-white"
						data-totp-picture
					>
					<p class="break-all">
						Key: <code data-totp-secret>{{ totp.data.value.secret }}</code>
					</p>
					<CTextField
						v-model="totpPassword"
						label="Your password"
						type="password"
						autocomplete="current-password"
						required
					/>
					<CTextField
						v-model="code"
						label="The code the app shows"
						inputmode="numeric"
						autocomplete="one-time-code"
						hint="Turning the codes on signs you out everywhere, here too."
						required
					/>
					<CButton
						type="submit"
						class="self-start"
						:busy="changes.confirm.isPending.value"
					>
						Turn on two-factor codes
					</CButton>
				</form>
				<form
					v-else
					class="flex flex-col gap-3"
					data-totp-begin-form
					@submit.prevent="begin"
				>
					<p data-totp-not-on>
						Off. With them on, signing in asks for a code from an authenticator app as well as your password.
					</p>
					<CTextField
						v-model="totpPassword"
						label="Your password"
						type="password"
						autocomplete="current-password"
						required
					/>
					<CButton
						type="submit"
						class="self-start"
						:busy="changes.begin.isPending.value"
					>
						Set up two-factor codes
					</CButton>
				</form>
			</div>
		</template>

		<div class="flex flex-col gap-3">
			<h3 class="font-medium">
				Signed-in devices
			</h3>
			<p
				v-if="sessions.isPending.value"
				class="text-muted"
				role="status"
			>
				Loading…
			</p>
			<p
				v-else-if="sessions.isError.value"
				class="flex flex-wrap items-center gap-3 text-danger"
				role="alert"
			>
				{{ sayProblem(sessions.error.value, 'The signed-in devices couldn\'t be loaded.') }}
				<CButton
					:busy="sessions.isFetching.value"
					@click="sessions.refetch()"
				>
					Try again
				</CButton>
			</p>
			<ul
				v-else
				class="flex flex-col"
				data-devices
			>
				<li
					v-for="device in devices"
					:key="device.id"
					class="flex min-h-tap flex-wrap items-center justify-between gap-3 border-b border-border py-2"
					:data-device="device.id"
				>
					<span class="flex min-w-0 flex-col">
						<span class="break-words">{{ device.name }}<template v-if="device.here"> (this one)</template></span>
						<span
							v-if="device.used"
							class="text-sm text-muted"
						>Last used {{ device.used }}</span>
					</span>
					<CButton
						v-if="!device.here"
						:busy="end.isPending.value && end.variables.value === device.id"
						data-end
						@click="endDevice(device.id, device.name)"
					>
						Sign out there
					</CButton>
				</li>
			</ul>
		</div>
	</SettingsSection>
</template>

<script setup lang="ts">
import {computed, onScopeDispose, ref, watch} from 'vue'
import {PASSWORD_MIN, PASSWORD_TOO_SHORT} from '@/auth/password'
import {currentSessionId, useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useServerInfo} from '@/client/queries/info'
import {useChangePassword, useEndSession, useSessions, useTotp, useTotpChanges, useTotpPicture} from '@/client/queries/settings'
import SettingsSection from '@/components/settings/SettingsSection.vue'
import CButton from '@/components/ui/CButton.vue'
import CTextField from '@/components/ui/CTextField.vue'
import {browserName} from '@/settings/browsers'
import {sayWhen} from '@/settings/when'
import {useNow} from '@/tasks/now'

// How the person signs in: password, two-factor codes, and where they are signed in.

const {user} = useSession()
const info = useServerInfo()
const {zone, today} = useNow()
const said = ref('')
const problem = ref('')

async function attempt(what: string, fallback: string, work: () => Promise<unknown>): Promise<boolean> {
	said.value = ''
	problem.value = ''
	try {
		await work()
		said.value = what
		return true
	} catch (error) {
		problem.value = sayProblem(error, fallback)
		return false
	}
}

const password = useChangePassword()
const oldPassword = ref('')
const newPassword = ref('')
const passwordError = ref('')

function changePassword(): void {
	passwordError.value = newPassword.value.length < PASSWORD_MIN ? PASSWORD_TOO_SHORT : ''
	if (passwordError.value) {
		return
	}
	// On success the sign-in is over: the sign-in page is next, and says so.
	void attempt('', 'The password couldn\'t be changed. Try again.', () => password.mutateAsync({old_password: oldPassword.value, new_password: newPassword.value}))
}

const local = () => user.value?.is_local_user === true && info.data.value?.totp_enabled === true
const totp = useTotp(local)
const changes = useTotpChanges()
const totpPassword = ref('')
const code = ref('')
const image = useTotpPicture(() => local() && totp.data.value?.begun === true && !totp.data.value.enabled)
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

async function begin(): Promise<void> {
	// The password stays in its field: the next step asks for it again.
	await attempt('', 'Two-factor codes couldn\'t be set up. Try again.', () => changes.begin.mutateAsync(totpPassword.value))
}

function confirm(): void {
	// On success the sign-in is over: the sign-in page is next.
	void attempt('', 'The code wasn\'t taken. Try again with a new one.', () => changes.confirm.mutateAsync({passcode: code.value.trim(), password: totpPassword.value}))
}

async function turnOff(): Promise<void> {
	if (await attempt('Two-factor codes are off.', 'Two-factor codes couldn\'t be turned off. Try again.', () => changes.turnOff.mutateAsync({password: totpPassword.value, totp_passcode: code.value.trim()}))) {
		totpPassword.value = ''
		code.value = ''
	}
}

const sessions = useSessions()
const end = useEndSession()
const devices = computed(() => (sessions.data.value ?? []).flatMap(each => each.id
	? [{
		id: each.id,
		name: browserName(each.device_info),
		used: sayWhen(each.last_active, zone.value, today.value),
		here: each.id === currentSessionId(),
	}]
	: []))

function endDevice(id: string, name: string): void {
	void attempt(`${name} is signed out.`, 'That device couldn\'t be signed out. Try again.', () => end.mutateAsync(id))
}
</script>
