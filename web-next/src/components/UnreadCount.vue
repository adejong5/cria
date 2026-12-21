<template>
	<span
		v-if="unread.count > 0"
		class="rounded-full bg-primary px-1.5 text-xs font-medium text-on-primary"
		data-unread-count
	>
		<span aria-hidden="true">{{ unread.count }}{{ unread.more ? '+' : '' }}</span>
		<span class="sr-only">{{ unread.more ? `${unread.count} or more unread` : `${unread.count} unread` }}</span>
	</span>
</template>

<script setup lang="ts">
import {useSession} from '@/auth/session'
import {useUnread} from '@/client/queries/notifications'

// How many of the newest notifications are unread, beside the way to them: "50+" when there may be more.

const {signedIn} = useSession()
const unread = useUnread(signedIn)
</script>
