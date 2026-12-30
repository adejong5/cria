import {describe, expect, it} from 'vitest'
import {lengthUntil, offeredTime, sayLength, stretchOf, timeAt} from '@/calendar/plan'

describe('planning a task', () => {
	it('starts at the quarter of an hour that was pointed at, and always within the day', () => {
		expect([0, 0.5, 0.5 + 14 / 1440, 0.5 + 15 / 1440, 1, -0.1].map(timeAt)).toEqual([0, 720, 720, 735, 1425, 0])
	})

	it('offers the next half hour today, and nine o\'clock on another day', () => {
		const now = new Date('2026-12-23T12:10:00Z')
		expect(offeredTime('2026-12-23', now, 'UTC')).toBe(12 * 60 + 30)
		expect(offeredTime('2026-12-24', now, 'UTC')).toBe(9 * 60)
		expect(offeredTime('2026-12-23', now, 'Europe/Berlin')).toBe(13 * 60 + 30)
		// Not past the end of the day.
		expect(offeredTime('2026-12-23', new Date('2026-12-23T23:45:00Z'), 'UTC')).toBe(23 * 60 + 30)
	})

	it('ends as long after its start as it lasts, also over midnight and when the clocks change', () => {
		expect(stretchOf('2026-12-23', 1410, 60, 'UTC').end.toISOString()).toBe('2026-12-24T00:30:00.000Z')
		// The clocks go from 1:59 to 3:00: an hour from 1:30 ends at 3:30.
		expect(lengthUntil('2026-03-08', 90, 210, 'America/New_York')).toBe(60)
	})

	it('takes an end that isn\'t after the start as on the day after', () => {
		expect(lengthUntil('2026-12-23', 600, 690, 'UTC')).toBe(90)
		expect(lengthUntil('2026-12-23', 1410, 30, 'UTC')).toBe(60)
	})

	it('says how long it lasts', () => {
		expect([15, 60, 90, 1440].map(sayLength)).toEqual(['15 min', '1 h', '1 h 30 min', '24 h'])
	})
})
