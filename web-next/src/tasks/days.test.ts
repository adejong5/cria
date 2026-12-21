import {describe, expect, it} from 'vitest'
import {addDays, dateLabel, dayHeading, dayIn, dayLabel, daysBetween, instantAt, isDay, knownZone, startOfDay, timeIn, weekdayName, weekdayOf} from '@/tasks/days'

describe('dayIn', () => {
	it('is the day it is where the person is', () => {
		const instant = new Date('2026-12-19T03:30:00Z')
		expect(dayIn(instant, 'UTC')).toBe('2026-12-19')
		expect(dayIn(instant, 'America/Chicago')).toBe('2026-12-18')
		expect(dayIn(instant, 'Pacific/Auckland')).toBe('2026-12-19')
		expect(dayIn(new Date('2026-12-18T11:30:00Z'), 'Pacific/Auckland')).toBe('2026-12-19')
	})
})

describe('isDay', () => {
	it('knows a day from something else', () => {
		expect(isDay('2026-12-18')).toBe(true)
		expect(isDay('')).toBe(false)
		expect(isDay('18.12.2026')).toBe(false)
		// A date there isn't.
		expect(isDay('2026-02-30')).toBe(false)
		// What an address can have in place of text.
		expect(isDay(undefined)).toBe(false)
		expect(isDay(['2026-12-21'])).toBe(false)
	})
})

describe('weekdayOf and weekdayName', () => {
	it('say which day of the week a day is', () => {
		expect(weekdayOf('2026-12-20')).toBe(0)
		expect(weekdayName('2026-12-20')).toBe('Sunday')
		expect(weekdayOf('2026-12-23')).toBe(3)
		expect(weekdayName('2026-12-23')).toBe('Wednesday')
	})
})

describe('knownZone', () => {
	it('is the zone, or the browser\'s own for none or one it doesn\'t know', () => {
		const own = Intl.DateTimeFormat().resolvedOptions().timeZone
		expect(knownZone('Europe/Berlin')).toBe('Europe/Berlin')
		expect(knownZone('GMT')).toBe('GMT')
		expect(knownZone('Not/AZone')).toBe(own)
		expect(knownZone('')).toBe(own)
		expect(knownZone(undefined)).toBe(own)
	})
})

describe('addDays and daysBetween', () => {
	it('count over the ends of months and years', () => {
		expect(addDays('2026-12-31', 1)).toBe('2027-01-01')
		expect(addDays('2028-03-01', -1)).toBe('2028-02-29')
		expect(addDays('2026-12-18', 0)).toBe('2026-12-18')
		expect(daysBetween('2026-12-18', '2027-01-01')).toBe(14)
		expect(daysBetween('2026-12-18', '2026-12-17')).toBe(-1)
	})
})

describe('startOfDay', () => {
	it('is midnight where the person is', () => {
		expect(startOfDay('2026-12-18', 'UTC').toISOString()).toBe('2026-12-18T00:00:00.000Z')
		expect(startOfDay('2026-12-18', 'America/Chicago').toISOString()).toBe('2026-12-18T06:00:00.000Z')
		expect(startOfDay('2026-12-18', 'Asia/Kolkata').toISOString()).toBe('2026-12-17T18:30:00.000Z')
		expect(startOfDay('2026-12-18', 'Pacific/Kiritimati').toISOString()).toBe('2026-12-17T10:00:00.000Z')
	})

	it('holds on the days the clocks change', () => {
		// Clocks go forward at 2:00: the day still starts at midnight, and is an hour short.
		expect(startOfDay('2026-03-08', 'America/Chicago').toISOString()).toBe('2026-03-08T06:00:00.000Z')
		expect(startOfDay('2026-03-09', 'America/Chicago').toISOString()).toBe('2026-03-09T05:00:00.000Z')
	})

	it('is the first instant of a day that has no midnight', () => {
		// Clocks went from 0:00 straight to 1:00 there on this day.
		const start = startOfDay('2018-11-04', 'America/Sao_Paulo')
		expect(dayIn(start, 'America/Sao_Paulo')).toBe('2018-11-04')
		expect(dayIn(new Date(start.getTime() - 1000), 'America/Sao_Paulo')).toBe('2018-11-03')
	})
})

describe('instantAt', () => {
	it('is the time the clocks show where the person is', () => {
		expect(instantAt('2026-12-18', 17 * 60, 'UTC').toISOString()).toBe('2026-12-18T17:00:00.000Z')
		expect(instantAt('2026-12-18', 17 * 60, 'America/Chicago').toISOString()).toBe('2026-12-18T23:00:00.000Z')
		expect(instantAt('2026-12-18', 9 * 60 + 30, 'Asia/Kolkata').toISOString()).toBe('2026-12-18T04:00:00.000Z')
		expect(instantAt('2026-12-18', 0, 'Pacific/Kiritimati').toISOString()).toBe('2026-12-17T10:00:00.000Z')
	})

	it('holds on the days the clocks change', () => {
		// Forward at 2:00: five in the afternoon is an hour sooner after midnight than on other days.
		expect(instantAt('2026-03-08', 17 * 60, 'America/Chicago').toISOString()).toBe('2026-03-08T22:00:00.000Z')
		expect(instantAt('2026-03-08', 60, 'America/Chicago').toISOString()).toBe('2026-03-08T07:00:00.000Z')
		// Late in a day that is an hour short: still that day.
		expect(instantAt('2026-03-08', 23 * 60 + 30, 'America/Chicago').toISOString()).toBe('2026-03-09T04:30:00.000Z')
		expect(instantAt('2026-11-01', 23 * 60 + 30, 'America/Chicago').toISOString()).toBe('2026-11-02T05:30:00.000Z')
		expect(instantAt('2026-11-01', 10, 'America/Chicago').toISOString()).toBe('2026-11-01T05:10:00.000Z')
		// Half past two isn't on the clocks that day: it is half past three.
		expect(instantAt('2026-03-08', 150, 'America/Chicago').toISOString()).toBe('2026-03-08T08:30:00.000Z')
		// Back at 2:00: five in the afternoon is an hour later after midnight.
		expect(instantAt('2026-11-01', 17 * 60, 'America/Chicago').toISOString()).toBe('2026-11-01T23:00:00.000Z')
		// Half past one comes twice: it is the first.
		expect(instantAt('2026-11-01', 90, 'America/Chicago').toISOString()).toBe('2026-11-01T06:30:00.000Z')
	})
})

describe('dayLabel', () => {
	const today = '2026-12-18'

	it('says a day near today by its name', () => {
		expect(dayLabel('2026-12-18', today)).toBe('Today')
		expect(dayLabel('2026-12-19', today)).toBe('Tomorrow')
		expect(dayLabel('2026-12-17', today)).toBe('Yesterday')
		expect(dayLabel('2026-12-21', today)).toBe('Monday')
		expect(dayLabel('2026-12-24', today)).toBe('Thursday')
	})

	it('says one further off by its date, with the year when it is another', () => {
		expect(dayLabel('2026-12-25', today)).toBe('Fri 25 Dec')
		expect(dayLabel('2026-12-10', today)).toBe('Thu 10 Dec')
		expect(dayLabel('2027-01-03', today)).toBe('3 Jan 2027')
		expect(dayLabel('2025-12-18', today)).toBe('18 Dec 2025')
	})
})

describe('dateLabel', () => {
	it('is the date, with the year when it is another', () => {
		expect(dateLabel('2026-12-18', '2026-12-18')).toBe('Fri 18 Dec')
		expect(dateLabel('2027-01-03', '2026-12-18')).toBe('3 Jan 2027')
	})
})

describe('dayHeading', () => {
	it('names the day and its date', () => {
		expect(dayHeading('2026-12-18', '2026-12-18')).toBe('Today · Fri 18 Dec')
		expect(dayHeading('2026-12-19', '2026-12-18')).toBe('Tomorrow · Sat 19 Dec')
		expect(dayHeading('2026-12-21', '2026-12-18')).toBe('Monday · 21 Dec')
		expect(dayHeading('2027-01-04', '2026-12-18')).toBe('Monday · 4 Jan 2027')
	})
})

describe('timeIn', () => {
	it('is the time of day where the person is, the way their language writes it', () => {
		const instant = new Date('2026-12-18T23:00:00Z')
		expect(timeIn(instant, 'America/Chicago', 'en-US')).toBe('5:00 PM')
		expect(timeIn(new Date('2026-12-18T13:05:00Z'), 'Europe/Berlin', 'en-GB')).toBe('14:05')
	})
})
