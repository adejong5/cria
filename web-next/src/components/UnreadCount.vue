<template>
	<span
		v-if="unread > 0"
		class="rounded-full bg-primary px-1.5 text-xs font-medium text-on-primary"
		data-unread-count
	>
		<span aria-hidden="true">{{ unread > 99 ? '99+' : unread }}</span>
		<span class="sr-only">{{ unread }} unread</span>
	</span>
</template>

<script setup lang="ts">
import {useSession} from '@/auth/session'
import {useUnread} from '@/client/queries/notifications'

// How many notifications are unread, beside the way to them.

const {signedIn} = useSession()
const unread = useUnread(signedIn)
</script>
