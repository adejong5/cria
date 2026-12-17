<template>
	<p class="text-muted">
		Enter the code from your authenticator app.
	</p>
	<CTextField
		ref="field"
		v-model="code"
		label="Code"
		autocomplete="one-time-code"
		inputmode="numeric"
		required
	/>
</template>

<script setup lang="ts">
import {useTemplateRef} from 'vue'
import CTextField from '@/components/ui/CTextField.vue'

/**
 * The second step of a sign-in to an account with 2FA: the code from the
 * authenticator app. The same after a password and after an OpenID provider.
 */
const code = defineModel<string>({default: ''})
const field = useTemplateRef<InstanceType<typeof CTextField>>('field')

defineExpose({focus: () => field.value?.focus()})
</script>
