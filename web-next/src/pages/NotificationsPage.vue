<template>
	<section class="mx-auto flex max-w-2xl flex-col gap-4 px-6 py-10">
		<header class="flex flex-wrap items-center gap-x-4 gap-y-2">
			<h1 class="mr-auto text-2xl font-semibold">
				Notifications
			</h1>
			<CButton
				v-if="markable"
				:busy="readAll.isPending.value"
				data-read-all
				@click="markAll"
			>
				Mark all as read
			</CButton>
			<RouterLink
				:to="{name: 'notification-settings'}"
				class="text-primary-text hover:underline"
			>
				Settings
			</RouterLink>
		</header>

		<p
			v-if="notifications.isPending.value"
			class="text-muted"
			role="status"
		>
			Loading…
		</p>
		<p
			v-else-if="notifications.isLoadingError.value"
			class="flex flex-wrap items-center gap-3 text-danger"
			role="alert"
		>
			{{ sayProblem(notifications.error.value, 'Your notifications couldn\'t be loaded.') }}
			<CButton
				:busy="notifications.isFetching.value"
				@click="notifications.refetch()"
			>
				Try again
			</CButton>
		</p>
		<EmptyState
			v-else-if="shown.length === 0"
			title="Nothing yet"
			data-none
		>
			Reminders, assignments, comments and mentions are listed here.
		</EmptyState>
		<template v-else>
			<ul
				class="flex flex-col"
				data-notifications
			>
				<li
					v-for="each in shown"
					:key="each.id"
					class="flex items-start gap-3 border-b border-border py-3"
					:data-notification="each.id"
					:data-unread="each.unread ? '' : undefined"
				>
					<span
						class="mt-2 size-2 shrink-0 rounded-full"
						:class="each.unread ? 'bg-primary' : ''"
						aria-hidden="true"
					/>
					<div class="flex min-w-0 flex-1 flex-col gap-0.5">
						<component
							:is="each.to ? RouterLink : 'span'"
							:to="each.to"
							class="break-words"
							:class="[each.unread ? 'font-medium' : '', each.to ? 'hover:underline' : '']"
							data-text
							@click="each.to && each.unread && mark(each.id)"
						>
							<span
								v-if="each.unread"
								class="sr-only"
							>Unread: </span>{{ each.text }}
						</component>
						<p
							v-if="each.more"
							class="break-words text-sm text-muted"
						>
							{{ each.more }}
						</p>
						<time
							v-if="each.at"
							class="text-sm text-muted"
							:datetime="each.at.toISOString()"
						>{{ each.when }}</time>
					</div>
					<CButton
						v-if="each.unread"
						look="plain"
						:aria-label="`Mark as read: ${each.text}`"
						data-read
						@click="mark(each.id)"
					>
						Mark read
					</CButton>
				</li>
			</ul>
			<MoreTasks
				:more="notifications.hasNextPage.value"
				:loading="notifications.isFetchingNextPage.value"
				:failed="notifications.isFetchNextPageError.value"
				@load="notifications.fetchNextPage()"
			/>
		</template>
		<p
			v-if="failed"
			class="text-danger"
			role="alert"
		>
			{{ failed }}
		</p>
	</section>
</template>

<script setup lang="ts">
import {computed, ref, watch} from 'vue'
import {RouterLink} from 'vue-router'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {useNotificationChanges, useNotifications} from '@/client/queries/notifications'
import MoreTasks from '@/components/tasks/MoreTasks.vue'
import CButton from '@/components/ui/CButton.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import {sayNotification} from '@/notifications/text'
import {dayIn, dayLabel, timeIn} from '@/tasks/days'
import {useNow} from '@/tasks/now'

// The notifications the server keeps for the person: what a push said,
// to read again, with what hasn't been read marked. Opening what one is
// about marks it as read.

const {user} = useSession()
const {zone, today} = useNow()
const notifications = useNotifications()
const {read, readAll} = useNotificationChanges()

const shown = computed(() => (notifications.data.value?.pages ?? []).flatMap(page => page.items ?? []).map(each => {
	const said = sayNotification(each, user.value?.id)
	return {
		...said,
		to: said.task ? {name: 'task', params: {id: said.task}} : said.list ? {name: 'list', params: {id: said.list}} : undefined,
		when: said.at ? `${dayLabel(dayIn(said.at, zone.value), today.value)}, ${timeIn(said.at, zone.value)}` : '',
	}
}))

// Something shown is unread, or there is more of the list that isn't loaded
// and may be: not once all were marked, until the list is asked for again.
const allMarked = ref(false)
watch(() => notifications.isFetching.value, fetching => {
	if (fetching) {
		allMarked.value = false
	}
})
const markable = computed(() => shown.value.some(each => each.unread) || (shown.value.length > 0 && notifications.hasNextPage.value && !allMarked.value))

const failed = ref('')
async function marking(change: Promise<unknown>): Promise<void> {
	failed.value = ''
	try {
		await change
	} catch (error) {
		// It shows as unread again: what the change marked was put back.
		failed.value = sayProblem(error, 'That couldn\'t be marked as read. Try again.')
	}
}
const mark = (notification: number) => marking(read.mutateAsync(notification))
const markAll = () => marking(readAll.mutateAsync().then(() => {
	allMarked.value = true
}))
</script>
