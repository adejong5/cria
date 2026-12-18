// Stands in for upstream's helpers/time/getDateWithTime where upstream's
// parser asks for it (see vite.config.ts): that one reads a default time
// from upstream's stores. Here a date without a time is a day, and stays
// at midnight.

export function getUserDefaultTimeParts(): {hours: number, minutes: number} | null {
	return null
}

export function getDateWithTime(date: Date): Date {
	const day = new Date(date)
	day.setHours(0, 0, 0, 0)
	return day
}
