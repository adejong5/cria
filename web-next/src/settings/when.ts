import {type Day, dayIn, dayLabel, timeIn} from '@/tasks/days'

/** A moment as the settings say it: "Today, 11:30 AM". Nothing for no date. */
export function sayWhen(at: string | undefined, zone: string, today: Day): string {
	const instant = at ? new Date(at) : null
	// Year 1 is the server's "never".
	if (instant === null || Number.isNaN(instant.getTime()) || instant.getUTCFullYear() < 1970) {
		return ''
	}
	return `${dayLabel(dayIn(instant, zone), today)}, ${timeIn(instant, zone)}`
}
