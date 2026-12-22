import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {type Known, listOf, NOTHING_SKIPPED, read, type Skipped} from './read'

// A Friday, a little after noon.
const NOW = new Date(2026, 11, 18, 12, 10)

const known: Known = {
	list: name => ['house', 'work', 'my list'].includes(name.toLowerCase()),
	person: name => name.toLowerCase() === 'sam',
}
const skip = (some: Partial<Skipped>): Skipped => ({...NOTHING_SKIPPED, ...some})
const due = (line: string) => read(line, 'todoist', known, NOTHING_SKIPPED, NOW)

// Upstream's parser asks the clock itself for "today".
beforeEach(() => vi.useFakeTimers({toFake: ['Date'], now: NOW}))
afterEach(() => vi.useRealTimers())

describe('reading a line', () => {
	it('reads the guide\'s example in both sets of shortcuts', () => {
		const expected = {title: 'Pick up the dry cleaning', due: {day: '2026-12-19', minutes: 17 * 60, instant: null}, list: 'House', priority: 3, labels: ['errands'], people: []}
		expect(read('Pick up the dry cleaning tomorrow at 5pm *errands +House !2', 'vikunja', known, NOTHING_SKIPPED, NOW)).toEqual(expected)
		expect(read('Pick up the dry cleaning tomorrow at 5pm @errands #House !2', 'todoist', known, NOTHING_SKIPPED, NOW)).toEqual(expected)
	})

	it.each([
		['today', '2026-12-18'],
		['tomorrow', '2026-12-19'],
		['next week', '2026-12-25'],
		['this weekend', '2026-12-19'],
		['end of month', '2026-12-31'],
		['monday', '2026-12-21'],
		['next friday', '2026-12-18'],
		['in 3 days', '2026-12-21'],
		['in 2 weeks', '2027-01-01'],
		['jan 17', '2027-01-17'],
		['17/01', '2027-01-17'],
		['2027-01-17', '2027-01-17'],
	])('reads "%s" as a day without a time', (words, day) => {
		expect(due(`Call the plumber ${words}`)).toMatchObject({title: 'Call the plumber', due: {day, minutes: null}})
	})

	it.each([
		['tomorrow at 5pm', '2026-12-19', 17 * 60],
		['tomorrow at 17:00', '2026-12-19', 17 * 60],
		['jan 17 at 9:30', '2027-01-17', 9 * 60 + 30],
		['monday at 12am', '2026-12-21', 0],
		['at 5pm', '2026-12-18', 17 * 60],
		['tonight', '2026-12-18', 21 * 60],
	])('reads "%s" as a day with a time', (words, day, minutes) => {
		expect(due(`Call the plumber ${words}`)).toMatchObject({title: 'Call the plumber', due: {day, minutes}})
	})

	it('reads "in two hours" as a moment, the same wherever it is read', () => {
		expect(due('Call the plumber in 2 hours').due).toEqual({day: '2026-12-18', minutes: 14 * 60 + 10, instant: new Date(2026, 11, 18, 14, 10)})
		expect(due('Call the plumber in 30 minutes').due?.instant).toEqual(new Date(2026, 11, 18, 12, 40))
		// So many days from now is a day, and a time of day that is said is that time.
		expect(due('Call the plumber in 3 days').due?.instant).toBeNull()
		expect(due('Call the plumber in 2 hours at 5pm').due).toMatchObject({minutes: 17 * 60, instant: null})
	})

	it('takes a time only from the words the parser read, not from the ones it left', () => {
		expect(due('Practice speech in 5 minutes tomorrow')).toMatchObject({title: 'Practice speech in 5 minutes', due: {day: '2026-12-19', minutes: null, instant: null}})
		expect(due('Call today about tonight')).toMatchObject({title: 'Call about tonight', due: {day: '2026-12-18', minutes: null, instant: null}})
		// Said twice: the parser takes the first, and that is a time.
		expect(due('Ask sam @ 4 desks tomorrow at 5pm')).toMatchObject({title: 'Ask sam desks at 5pm', due: {day: '2026-12-19', minutes: 4 * 60}})
	})

	it('takes a label or a person written twice, in whatever case, for one', () => {
		expect(read('Plan @Errands @errands @ERRANDS +sam +Sam', 'todoist', known)).toEqual({title: 'Plan', due: null, list: null, priority: null, labels: ['Errands'], people: ['sam']})
	})

	it('reads lists, labels, people and priority in each set of shortcuts', () => {
		expect(read('Plan *a *b +Work @sam !1', 'vikunja', known)).toEqual({title: 'Plan', due: null, list: 'Work', priority: 4, labels: ['a', 'b'], people: ['sam']})
		expect(read('Plan @a @b #Work +sam !1', 'todoist', known)).toEqual({title: 'Plan', due: null, list: 'Work', priority: 4, labels: ['a', 'b'], people: ['sam']})
		expect(read('Plan #"My list" @\'two words\'', 'todoist', known)).toMatchObject({title: 'Plan', list: 'My list', labels: ['two words']})
	})

	it('finds the list alone the way the whole reading does', () => {
		expect(listOf('Plan @a tomorrow #Work +sam', 'todoist', known.list)).toBe('Work')
		expect(listOf('Plan #nowhere', 'todoist', known.list)).toBeNull()
		expect(listOf('"Plan #Work"', 'todoist', known.list)).toBeNull()
		expect(listOf('Plan #Work', 'todoist', known.list, skip({list: true}))).toBeNull()
		// A label's sign comes first: this is a label, as it is for the whole reading.
		expect(listOf('Plan @#Work', 'todoist', known.list)).toBe(read('Plan @#Work', 'todoist', known).list)
	})

	it('leaves a list or a person that isn\'t there as words', () => {
		expect(read('Issue #42 for +robin', 'todoist', known)).toEqual({title: 'Issue #42 for +robin', due: null, list: null, priority: null, labels: [], people: []})
	})

	it('leaves what was taken back as words, and still reads the rest', () => {
		const line = 'Read Tomorrow never dies tomorrow @film @later #Work +sam !2'
		expect(read(line, 'todoist', known, skip({due: true}), NOW)).toMatchObject({title: 'Read Tomorrow never dies tomorrow', due: null, list: 'Work'})
		expect(read(line, 'todoist', known, skip({labels: ['FILM']}), NOW)).toMatchObject({title: 'Read never dies @film', labels: ['later']})
		expect(read(line, 'todoist', known, skip({list: true, priority: true, people: ['sam']}), NOW)).toMatchObject({title: 'Read never dies #Work +sam !2', list: null, priority: null, people: []})
	})

	it('reads nothing from a line in quotes, or one that would have no title left', () => {
		expect(read('"Buy milk tomorrow #Work"', 'todoist', known)).toEqual({title: 'Buy milk tomorrow #Work', due: null, list: null, priority: null, labels: [], people: []})
		expect(read(' tomorrow #Work ', 'todoist', known)).toEqual({title: 'tomorrow #Work', due: null, list: null, priority: null, labels: [], people: []})
	})

	it('reads "!1" to "!4" as P1 to P4, and leaves any other number as words', () => {
		const said = (line: string) => [read(line, 'todoist', known).title, read(line, 'todoist', known).priority]
		expect(said('Plan !1')).toEqual(['Plan', 4])
		expect(said('Plan !2')).toEqual(['Plan', 3])
		expect(said('Plan !3')).toEqual(['Plan', 2])
		// P4 is no priority: it is read, and says none.
		expect(said('Plan !4')).toEqual(['Plan', 0])
		expect(said('Plan !5')).toEqual(['Plan !5', null])
		expect(said('Plan !0')).toEqual(['Plan !0', null])
		// A number that is no level doesn't keep the next one from being read.
		expect(said('Plan !5 !2')).toEqual(['Plan !5', 3])
	})

	it('leaves words for repeating and "!0" in the title', () => {
		expect(due('Water the plants every week !0')).toEqual({title: 'Water the plants every week !0', due: null, list: null, priority: null, labels: [], people: []})
	})

	it('doesn\'t take a number in the title for a date', () => {
		expect(due('Buy 2 apples and the 9/11 report for sam')).toMatchObject({title: 'Buy 2 apples and the 9/11 report for sam', due: null})
	})
})
