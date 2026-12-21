import {describe, expect, it} from 'vitest'
import {allDaySpan, barsOn, blocksOn, daysOf, type Entry, isDay, rangeOf, weekOf} from '@/calendar/week'

function entry(title: string, start: string, end: string, allDay = false): Entry {
	return {key: title, title, start: new Date(start), end: new Date(end), allDay}
}

describe('a week', () => {
	it('starts on the day the person\'s weeks start', () => {
		// 23 December 2026 is a Wednesday.
		expect(weekOf('2026-12-23', 1)).toBe('2026-12-21')
		expect(weekOf('2026-12-23', 0)).toBe('2026-12-20')
		expect(weekOf('2026-12-20', 0)).toBe('2026-12-20')
		expect(weekOf('2026-12-20', 1)).toBe('2026-12-14')
		expect(weekOf('2026-12-23', 6)).toBe('2026-12-19')
		// A setting that is no day of the week: Sunday.
		expect(weekOf('2026-12-23', 9)).toBe('2026-12-20')
	})

	it('has seven days, over the end of a year too', () => {
		expect(daysOf('2026-12-28')).toEqual(['2026-12-28', '2026-12-29', '2026-12-30', '2026-12-31', '2027-01-01', '2027-01-02', '2027-01-03'])
	})

	it('knows a day from what isn\'t one', () => {
		expect(isDay('2026-12-21')).toBe(true)
		expect(isDay('2026-02-30')).toBe(false)
		expect(isDay('21-12-2026')).toBe(false)
		expect(isDay(undefined)).toBe(false)
		expect(isDay(['2026-12-21'])).toBe(false)
	})

	it('is asked for with two hours more on each side', () => {
		expect(rangeOf('2026-12-21', 'UTC')).toEqual({from: new Date('2026-12-20T22:00:00Z'), to: new Date('2026-12-28T02:00:00Z')})
		expect(rangeOf('2026-12-21', 'America/Los_Angeles').from).toEqual(new Date('2026-12-21T06:00:00Z'))
	})
})

describe('an all-day event', () => {
	const christmas = entry('Christmas', '2026-12-25T00:00:00Z', '2026-12-26T00:00:00Z', true)

	it('is on the days its dates say in UTC', () => {
		expect(allDaySpan(christmas)).toEqual({first: '2026-12-25', last: '2026-12-25'})
		expect(allDaySpan(entry('Trip', '2026-12-24T00:00:00Z', '2026-12-28T00:00:00Z', true))).toEqual({first: '2026-12-24', last: '2026-12-27'})
		// One that ends when it starts is still on its day.
		expect(allDaySpan(entry('Odd', '2026-12-24T00:00:00Z', '2026-12-24T00:00:00Z', true))).toEqual({first: '2026-12-24', last: '2026-12-24'})
	})

	it('is on the same day of the week whatever the time zone: the zone isn\'t asked', () => {
		const week = daysOf('2026-12-21')
		// barsOn takes no time zone at all: east or west of UTC, Friday is Friday.
		expect(barsOn([christmas], week).map(bar => [bar.from, bar.days])).toEqual([[4, 1]])
	})

	it('is cut to the days shown, and says so', () => {
		const week = daysOf('2026-12-21')
		const [trip] = barsOn([entry('Trip', '2026-12-19T00:00:00Z', '2026-12-23T00:00:00Z', true)], week)
		expect(trip).toMatchObject({from: 0, days: 2, before: true, after: false})
		const [long] = barsOn([entry('Away', '2026-12-26T00:00:00Z', '2027-01-05T00:00:00Z', true)], week)
		expect(long).toMatchObject({from: 5, days: 2, before: false, after: true})
		expect(barsOn([entry('Before', '2026-12-19T00:00:00Z', '2026-12-21T00:00:00Z', true)], week)).toEqual([])
		expect(barsOn([entry('After', '2026-12-28T00:00:00Z', '2026-12-29T00:00:00Z', true)], week)).toEqual([])
	})

	it('is not among the entries with a time', () => {
		expect(blocksOn([christmas], '2026-12-25', 'UTC')).toEqual([])
		expect(barsOn([entry('Lunch', '2026-12-25T12:00:00Z', '2026-12-25T13:00:00Z')], daysOf('2026-12-21'))).toEqual([])
	})

	it('on one day alone shows there', () => {
		expect(barsOn([christmas], ['2026-12-25']).map(bar => [bar.from, bar.days])).toEqual([[0, 1]])
		expect(barsOn([christmas], ['2026-12-24'])).toEqual([])
	})
})

describe('an event with a time', () => {
	const lunch = entry('Lunch', '2026-12-21T12:00:00Z', '2026-12-21T13:00:00Z')

	it('is where the clocks of the person\'s time zone have it', () => {
		expect(blocksOn([lunch], '2026-12-21', 'UTC')).toMatchObject([{from: 720, to: 780, column: 0, columns: 1}])
		expect(blocksOn([lunch], '2026-12-21', 'Europe/Berlin')).toMatchObject([{from: 780, to: 840}])
		// In Auckland it is already the next day.
		expect(blocksOn([lunch], '2026-12-21', 'Pacific/Auckland')).toEqual([])
		expect(blocksOn([lunch], '2026-12-22', 'Pacific/Auckland')).toMatchObject([{from: 60, to: 120}])
	})

	it('over midnight is on both days, cut at midnight', () => {
		const party = entry('Party', '2026-12-21T22:00:00Z', '2026-12-22T02:00:00Z')
		expect(blocksOn([party], '2026-12-21', 'UTC')).toMatchObject([{from: 1320, to: 1440, before: false, after: true}])
		expect(blocksOn([party], '2026-12-22', 'UTC')).toMatchObject([{from: 0, to: 120, before: true, after: false}])
		expect(blocksOn([party], '2026-12-23', 'UTC')).toEqual([])
	})

	it('that ends at midnight is not on the next day', () => {
		const late = entry('Late', '2026-12-21T23:00:00Z', '2026-12-22T00:00:00Z')
		expect(blocksOn([late], '2026-12-21', 'UTC')).toMatchObject([{from: 1380, to: 1440, after: false}])
		expect(blocksOn([late], '2026-12-22', 'UTC')).toEqual([])
	})

	it('is drawn no shorter than half an hour, and never past midnight', () => {
		expect(blocksOn([entry('Call', '2026-12-21T09:00:00Z', '2026-12-21T09:05:00Z')], '2026-12-21', 'UTC')).toMatchObject([{from: 540, to: 570}])
		expect(blocksOn([entry('Moment', '2026-12-21T09:00:00Z', '2026-12-21T09:00:00Z')], '2026-12-21', 'UTC')).toMatchObject([{from: 540, to: 570}])
		expect(blocksOn([entry('Last', '2026-12-21T23:50:00Z', '2026-12-21T23:55:00Z')], '2026-12-21', 'UTC')).toMatchObject([{from: 1410, to: 1440}])
	})

	it('stands beside the ones at the same time', () => {
		const blocks = blocksOn([
			entry('A', '2026-12-21T09:00:00Z', '2026-12-21T11:00:00Z'),
			entry('B', '2026-12-21T10:00:00Z', '2026-12-21T12:00:00Z'),
			entry('C', '2026-12-21T11:00:00Z', '2026-12-21T12:00:00Z'),
			entry('D', '2026-12-21T14:00:00Z', '2026-12-21T15:00:00Z'),
		], '2026-12-21', 'UTC')
		expect(blocks.map(block => [block.entry.title, block.column, block.columns])).toEqual([
			['A', 0, 2],
			['B', 1, 2],
			// Where A was: it has ended.
			['C', 0, 2],
			['D', 0, 1],
		])
	})

	it('is at its hour on the day the clocks change', () => {
		// 29 March 2026: Berlin's clocks go from 2:00 to 3:00.
		const nine = entry('Nine', '2026-03-29T07:00:00Z', '2026-03-29T08:00:00Z')
		expect(blocksOn([nine], '2026-03-29', 'Europe/Berlin')).toMatchObject([{from: 540, to: 600}])
	})
})
