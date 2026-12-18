import {computed, type ComputedRef, readonly, ref} from 'vue'
import {useSession} from '@/auth/session'
import {type Day, dayIn, knownZone} from '@/tasks/days'

// The time, for what depends on it: which day is today, what is late. It
// moves on by the minute, so a screen left open over midnight turns the page.

const now = ref(new Date())
let ticking: ReturnType<typeof setInterval> | undefined

function tick(): void {
	now.value = new Date()
}

/** The time now, the person's time zone, and the day it is there. */
export function useNow(): {now: Readonly<typeof now>, zone: ComputedRef<string>, today: ComputedRef<Day>} {
	if (ticking === undefined) {
		ticking = setInterval(tick, 60_000)
		// A tab that was asleep is behind: it catches up when it is looked at again.
		document.addEventListener('visibilitychange', () => {
			if (document.visibilityState === 'visible') {
				tick()
			}
		})
	}
	const {user} = useSession()
	const zone = computed(() => knownZone(user.value?.settings?.timezone))
	const today = computed(() => dayIn(now.value, zone.value))
	return {now: readonly(now), zone, today}
}

/** For tests: the time is what they say. */
export function setNow(to: Date): void {
	now.value = to
}
