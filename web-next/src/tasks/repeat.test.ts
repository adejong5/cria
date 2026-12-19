import {describe, expect, it} from 'vitest'
import {classicRepeat, presetsFor, type Rule, ruleOf, rruleOf, sameInMonth, sameRule, sayRepeat, sayRule, saySkips, weekdayOf} from '@/tasks/repeat'

const ZONE = 'America/Chicago'
const rule = (over: Partial<Rule>): Rule => ({unit: 'WEEKLY', every: 1, days: [], inMonth: null, inYear: null, ends: {kind: 'never'}, ...over})

describe('a rule the editor can hold', () => {
	it('is read from what the server keeps, whatever the order of its parts', () => {
		expect(ruleOf('FREQ=WEEKLY;INTERVAL=2;BYDAY=TH,MO', ZONE)).toEqual(rule({every: 2, days: ['MO', 'TH']}))
		expect(ruleOf('BYDAY=FR;FREQ=WEEKLY', ZONE)).toEqual(rule({days: ['FR']}))
		expect(ruleOf('RRULE:freq=daily', ZONE)).toEqual(rule({unit: 'DAILY'}))
		expect(ruleOf('FREQ=MONTHLY;BYMONTHDAY=15', ZONE)).toEqual(rule({unit: 'MONTHLY', inMonth: {kind: 'date', date: 15}}))
		expect(ruleOf('FREQ=MONTHLY;BYDAY=2TU', ZONE)).toEqual(rule({unit: 'MONTHLY', inMonth: {kind: 'weekday', nth: 2, day: 'TU'}}))
		expect(ruleOf('FREQ=MONTHLY;BYDAY=-1FR', ZONE)).toEqual(rule({unit: 'MONTHLY', inMonth: {kind: 'weekday', nth: -1, day: 'FR'}}))
		expect(ruleOf('FREQ=YEARLY;WKST=MO', ZONE)).toEqual(rule({unit: 'YEARLY'}))
		// As the server orders a year's date behind how often.
		expect(ruleOf('FREQ=YEARLY;INTERVAL=2;COUNT=3;BYMONTH=12;BYMONTHDAY=18', ZONE)).toEqual(rule({unit: 'YEARLY', every: 2, inYear: {month: 12, date: 18}, ends: {kind: 'after', times: 3}}))
		expect(ruleOf('FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1', ZONE)).toEqual(rule({unit: 'YEARLY', inYear: {month: 2, date: -1}}))
		expect(ruleOf('FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29', ZONE)).toEqual(rule({unit: 'YEARLY', inYear: {month: 2, date: 29}}))
		// As the server writes a weekday counted from the start of the month.
		expect(ruleOf('FREQ=MONTHLY;BYDAY=+4FR', ZONE)).toEqual(rule({unit: 'MONTHLY', inMonth: {kind: 'weekday', nth: 4, day: 'FR'}}))
		expect(ruleOf('FREQ=MONTHLY;BYMONTHDAY=+15', ZONE)).toEqual(rule({unit: 'MONTHLY', inMonth: {kind: 'date', date: 15}}))
		expect(ruleOf('FREQ=DAILY;COUNT=5', ZONE)).toEqual(rule({unit: 'DAILY', ends: {kind: 'after', times: 5}}))
	})

	it('ends on the day its UNTIL is in the task\'s time zone', () => {
		// The end of 5 January in Chicago, as the server keeps it.
		expect(ruleOf('FREQ=DAILY;UNTIL=20270106T055959Z', ZONE)?.ends).toEqual({kind: 'on', day: '2027-01-05'})
		expect(ruleOf('FREQ=DAILY;UNTIL=20270105T235959', ZONE)?.ends).toEqual({kind: 'on', day: '2027-01-05'})
		expect(ruleOf('FREQ=DAILY;UNTIL=20270105', ZONE)?.ends).toEqual({kind: 'on', day: '2027-01-05'})
	})

	it('is written as the server takes it, and reads back the same', () => {
		for (const [made, written] of [
			[rule({unit: 'DAILY'}), 'FREQ=DAILY'],
			[rule({every: 2, days: ['TH', 'MO']}), 'FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH'],
			[rule({unit: 'MONTHLY', inMonth: {kind: 'date', date: 31}}), 'FREQ=MONTHLY;BYMONTHDAY=31'],
			[rule({unit: 'MONTHLY', every: 3, inMonth: {kind: 'weekday', nth: -1, day: 'FR'}}), 'FREQ=MONTHLY;INTERVAL=3;BYDAY=-1FR'],
			[rule({unit: 'YEARLY', ends: {kind: 'after', times: 3}}), 'FREQ=YEARLY;COUNT=3'],
			[rule({unit: 'YEARLY', every: 2, inYear: {month: 12, date: 18}}), 'FREQ=YEARLY;INTERVAL=2;BYMONTH=12;BYMONTHDAY=18'],
			[rule({unit: 'DAILY', ends: {kind: 'on', day: '2027-01-05'}}), 'FREQ=DAILY;UNTIL=20270105T235959'],
		] as const) {
			expect(rruleOf(made)).toBe(written)
			expect(sameRule(ruleOf(written, ZONE), made)).toBe(true)
		}
	})

	it('is not one that says more than the editor holds', () => {
		for (const more of [
			'FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1',
			'FREQ=YEARLY;BYMONTH=3',
			'FREQ=YEARLY;BYMONTHDAY=3',
			'FREQ=YEARLY;BYMONTH=3,6;BYMONTHDAY=3',
			'FREQ=YEARLY;BYMONTH=13;BYMONTHDAY=3',
			// A date the month never has.
			'FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30',
			'FREQ=YEARLY;BYMONTH=4;BYMONTHDAY=31',
			'FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=3;BYDAY=MO',
			'FREQ=MONTHLY;BYMONTH=3;BYMONTHDAY=3',
			'FREQ=WEEKLY;BYDAY=MO;BYMONTHDAY=3',
			'FREQ=MONTHLY;BYMONTHDAY=1,15',
			'FREQ=MONTHLY;BYDAY=1MO,3MO',
			'FREQ=MONTHLY;BYDAY=5MO',
			'FREQ=WEEKLY;BYDAY=1MO',
			'FREQ=DAILY;BYDAY=MO',
			'FREQ=WEEKLY;WKST=SU',
			'FREQ=DAILY;COUNT=2;UNTIL=20270105',
			'FREQ=HOURLY',
			'FREQ=DAILY;INTERVAL=0',
			'FREQ=DAILY;FREQ=WEEKLY',
			'every day',
			'',
		]) {
			expect(ruleOf(more, ZONE), more).toBeNull()
		}
		expect(sameRule(null, null)).toBe(false)
	})
})

describe('a rule in words', () => {
	// A Friday.
	const due = '2026-12-18'

	it('says how often, and on which days', () => {
		expect(weekdayOf(due)).toBe('FR')
		for (const [written, says] of [
			['FREQ=DAILY', 'Every day'],
			['FREQ=DAILY;INTERVAL=2', 'Every other day'],
			['FREQ=DAILY;INTERVAL=10', 'Every 10 days'],
			['FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', 'Every weekday'],
			['FREQ=WEEKLY', 'Every Friday'],
			['FREQ=WEEKLY;INTERVAL=2;BYDAY=FR', 'Every other Friday'],
			['FREQ=WEEKLY;BYDAY=MO,TH', 'Every Monday and Thursday'],
			['FREQ=WEEKLY;BYDAY=MO,WE,FR', 'Every Monday, Wednesday and Friday'],
			['FREQ=WEEKLY;INTERVAL=3;BYDAY=FR', 'Every 3 weeks on Friday'],
			['FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH', 'Every other week on Monday and Thursday'],
			['FREQ=MONTHLY', 'Every month on the 18th'],
			['FREQ=MONTHLY;BYMONTHDAY=1', 'Every month on the 1st'],
			['FREQ=MONTHLY;BYMONTHDAY=22', 'Every month on the 22nd'],
			['FREQ=MONTHLY;BYMONTHDAY=13', 'Every month on the 13th'],
			['FREQ=MONTHLY;BYMONTHDAY=-1', 'Every month on the last day'],
			['FREQ=MONTHLY;INTERVAL=2;BYDAY=3FR', 'Every other month on the third Friday'],
			['FREQ=MONTHLY;BYDAY=-1FR', 'Every month on the last Friday'],
			['FREQ=YEARLY', 'Every year on 18 Dec'],
			['FREQ=YEARLY;INTERVAL=4', 'Every 4 years on 18 Dec'],
			// A year's own date, whenever the task is due now.
			['FREQ=YEARLY;BYMONTH=3;BYMONTHDAY=1', 'Every year on 1 Mar'],
			['FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1', 'Every year on the last day of Feb'],
			['FREQ=DAILY;COUNT=5', 'Every day, 5 more times'],
			['FREQ=DAILY;COUNT=1', 'Every day, once more'],
			['FREQ=DAILY;UNTIL=20261231', 'Every day, until 31 Dec'],
			['FREQ=DAILY;UNTIL=20270105', 'Every day, until 5 Jan 2027'],
		] as const) {
			expect(sayRule(ruleOf(written, ZONE)!, due, due), written).toBe(says)
		}
	})

	it('leaves out what only a due date says, for a task without one', () => {
		expect(sayRule(ruleOf('FREQ=WEEKLY', ZONE)!, '')).toBe('Every week')
		expect(sayRule(ruleOf('FREQ=MONTHLY;INTERVAL=2', ZONE)!, '')).toBe('Every other month')
		expect(sayRule(ruleOf('FREQ=YEARLY', ZONE)!, '')).toBe('Every year')
	})
})

describe('the repeats offered', () => {
	it('name the day the task is due', () => {
		expect(presetsFor('2026-12-18').map(preset => [preset.id, preset.label, rruleOf(preset.rule)])).toEqual([
			['daily', 'Every day', 'FREQ=DAILY'],
			['weekdays', 'Every weekday', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR'],
			['weekly', 'Every Friday', 'FREQ=WEEKLY;BYDAY=FR'],
			['monthly-date', 'Every month on the 18th', 'FREQ=MONTHLY;BYMONTHDAY=18'],
			['monthly-weekday', 'Every month on the third Friday', 'FREQ=MONTHLY;BYDAY=3FR'],
			['yearly', 'Every year on 18 Dec', 'FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=18'],
		])
	})

	it('offer the last of a weekday for its fifth, which not every month has', () => {
		// The fifth Thursday of December 2026.
		expect(rruleOf(presetsFor('2026-12-31').find(preset => preset.id === 'monthly-weekday')!.rule)).toBe('FREQ=MONTHLY;BYDAY=-1TH')
		// The fourth Friday, with no fifth after it, is still the fourth.
		expect(rruleOf(presetsFor('2026-12-25').find(preset => preset.id === 'monthly-weekday')!.rule)).toBe('FREQ=MONTHLY;BYDAY=4FR')
		expect(rruleOf(presetsFor('2027-02-28').find(preset => preset.id === 'monthly-weekday')!.rule)).toBe('FREQ=MONTHLY;BYDAY=4SU')
	})

	it('offer the last day of the month for a task due on one, and say what a late date skips', () => {
		const monthly = (due: string) => presetsFor(due).find(preset => preset.id === 'monthly-date')!
		expect([monthly('2026-12-31').label, rruleOf(monthly('2026-12-31').rule)]).toEqual(['Every month on the last day', 'FREQ=MONTHLY;BYMONTHDAY=-1'])
		expect(rruleOf(monthly('2026-11-30').rule)).toBe('FREQ=MONTHLY;BYMONTHDAY=-1')
		// The 28th of a February that ends there is in every month.
		expect(rruleOf(monthly('2027-02-28').rule)).toBe('FREQ=MONTHLY;BYMONTHDAY=28')
		// The 30th of a month with 31 days is the 30th.
		expect(rruleOf(monthly('2026-12-30').rule)).toBe('FREQ=MONTHLY;BYMONTHDAY=30')
		expect(saySkips(monthly('2026-12-30').rule, '2026-12-30')).toBe('Months without a 30th are skipped.')
		expect(saySkips(ruleOf('FREQ=MONTHLY', ZONE)!, '2026-12-29')).toBe('Months without a 29th are skipped.')
		expect(saySkips(monthly('2026-12-31').rule, '2026-12-31')).toBe('')
		expect(saySkips(monthly('2026-12-18').rule, '2026-12-18')).toBe('')
		expect(saySkips(ruleOf('FREQ=YEARLY', ZONE)!, '2026-12-31')).toBe('')
	})

	it('name a year\'s date, and the last day of February for a task due on the 29th', () => {
		const yearly = (due: string) => presetsFor(due).find(preset => preset.id === 'yearly')!
		expect([yearly('2028-02-29').label, rruleOf(yearly('2028-02-29').rule)]).toEqual(['Every year on the last day of Feb', 'FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=-1'])
		expect(rruleOf(yearly('2027-02-28').rule)).toBe('FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=28')
		expect(saySkips(ruleOf('FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29', ZONE)!, '2026-12-18')).toBe('Years without a 29 Feb are skipped.')
		expect(saySkips(ruleOf('FREQ=YEARLY', ZONE)!, '2028-02-29')).toBe('Years without a 29 Feb are skipped.')
		expect(saySkips(yearly('2028-02-29').rule, '2028-02-29')).toBe('')
	})

	it('read back as themselves', () => {
		for (const preset of presetsFor('2026-12-18')) {
			expect(sameRule(ruleOf(rruleOf(preset.rule), ZONE), preset.rule)).toBe(true)
		}
	})
})

describe('a time in a month', () => {
	it('is the same as another by what it is', () => {
		expect(sameInMonth({kind: 'date', date: 1}, {kind: 'date', date: 1})).toBe(true)
		expect(sameInMonth({kind: 'date', date: 1}, {kind: 'date', date: 2})).toBe(false)
		expect(sameInMonth({kind: 'weekday', nth: -1, day: 'FR'}, {kind: 'weekday', nth: -1, day: 'FR'})).toBe(true)
		expect(sameInMonth({kind: 'weekday', nth: 1, day: 'FR'}, {kind: 'weekday', nth: 1, day: 'MO'})).toBe(false)
		expect(sameInMonth({kind: 'weekday', nth: 1, day: 'FR'}, {kind: 'date', date: 1})).toBe(false)
		expect(sameInMonth(null, null)).toBe(true)
		expect(sameInMonth(null, {kind: 'date', date: 1})).toBe(false)
	})
})

describe('how a task repeats, in a sentence', () => {
	const has = {from: 'due' as const, classic: {after: 0, mode: 0}, due: '2026-12-18', zone: ZONE, today: '2026-12-18'}

	it('says its rule, where it counts from, a rule it can\'t hold as written, and nothing for none', () => {
		expect(sayRepeat({...has, rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=FR'})).toBe('Every other Friday')
		expect(sayRepeat({...has, rrule: 'FREQ=DAILY', from: 'completion'})).toBe('Every day, counted from the day it is finished')
		expect(sayRepeat({...has, rrule: 'FREQ=YEARLY;BYMONTH=3'})).toBe('By a rule set elsewhere: FREQ=YEARLY;BYMONTH=3')
		expect(sayRepeat({...has, rrule: '', classic: {after: 86_400 * 3, mode: 0}})).toBe('Every 3 days')
		expect(sayRepeat({...has, rrule: ''})).toBe('')
	})
})

describe('a repeat set in the classic app', () => {
	it('is said, and comes to a rule when it is days or weeks', () => {
		expect(classicRepeat({after: 0, mode: 0})).toBeNull()
		expect(classicRepeat({after: 86_400 * 3, mode: 0})).toMatchObject({says: 'Every 3 days', fromDone: false, rule: {unit: 'DAILY', every: 3}})
		expect(classicRepeat({after: 86_400 * 14, mode: 0})).toMatchObject({says: 'Every other week', rule: {unit: 'WEEKLY', every: 2}})
		expect(classicRepeat({after: 86_400, mode: 2})).toMatchObject({says: 'Every day, counted from the day it is finished', fromDone: true})
		expect(classicRepeat({after: 0, mode: 1})).toMatchObject({says: 'Every month', rule: {unit: 'MONTHLY', every: 1}})
		expect(classicRepeat({after: 3600 * 6, mode: 0})).toMatchObject({says: 'Every 6 hours', rule: null})
		expect(classicRepeat({after: 5400, mode: 0})).toMatchObject({says: 'Every 90 minutes', rule: null})
	})
})
