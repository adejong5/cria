import {afterEach, describe, expect, it} from 'vitest'
import {enableAutoUnmount, mount, type VueWrapper} from '@vue/test-utils'
import RepeatField from '@/components/tasks/panel/RepeatField.vue'

enableAutoUnmount(afterEach)

// A Friday, the 18th: the third Friday of December 2026.
const base = {rrule: '', from: 'due' as 'due' | 'completion', due: '2026-12-18', zone: 'America/Chicago', today: '2026-12-18', stalled: false, classic: {after: 0, mode: 0}}
const field = (props: Partial<typeof base> = {}) => mount(RepeatField, {props: {...base, ...props}})

const choice = (wrapper: VueWrapper) => (wrapper.find('[data-field="repeat"]').element as HTMLSelectElement).value
const choices = (wrapper: VueWrapper) => wrapper.findAll('[data-field="repeat"] option').map(option => option.text())
const saved = (wrapper: VueWrapper) => (wrapper.emitted('save') ?? []).map(([repeat]) => repeat)
const says = (wrapper: VueWrapper) => wrapper.find('[data-repeat-says]').exists() ? wrapper.find('[data-repeat-says]').text() : ''

async function choose(wrapper: VueWrapper, value: string): Promise<void> {
	await wrapper.find('[data-field="repeat"]').setValue(value)
}

describe('the repeat of a task', () => {
	it('offers the usual ones, named for the day the task is due', () => {
		const wrapper = field()
		expect(choices(wrapper)).toEqual(['Doesn\'t repeat', 'Every day', 'Every weekday', 'Every Friday', 'Every month on the 18th', 'Every month on the third Friday', 'Every year on 18 Dec', 'Custom…'])
		expect(choice(wrapper)).toBe('')
		expect(says(wrapper)).toBe('')
	})

	it('saves the rule each choice says, and reads it back as that choice', async () => {
		for (const [id, rrule, words] of [
			['daily', 'FREQ=DAILY', 'Every day.'],
			['weekdays', 'FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR', 'Every weekday.'],
			['weekly', 'FREQ=WEEKLY;BYDAY=FR', 'Every Friday.'],
			['monthly-date', 'FREQ=MONTHLY;BYMONTHDAY=18', 'Every month on the 18th.'],
			['monthly-weekday', 'FREQ=MONTHLY;BYDAY=3FR', 'Every month on the third Friday.'],
			['yearly', 'FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=18', 'Every year on 18 Dec.'],
		] as const) {
			const wrapper = field()
			await choose(wrapper, id)
			expect(saved(wrapper)).toEqual([{rrule, repeat_from: 'due'}])
			// As the server gives it back.
			await wrapper.setProps({rrule})
			expect(choice(wrapper)).toBe(id)
			expect(says(wrapper)).toBe(words)
			expect(wrapper.find('[data-repeat-custom]').exists()).toBe(false)
		}
	})

	it('reads a rule as its choice however the server wrote it', () => {
		expect(choice(field({rrule: 'FREQ=WEEKLY;WKST=MO;BYDAY=FR'}))).toBe('weekly')
		expect(choice(field({rrule: 'FREQ=MONTHLY;INTERVAL=1;BYMONTHDAY=18'}))).toBe('monthly-date')
		expect(choice(field({rrule: 'FREQ=MONTHLY;BYDAY=+3FR'}))).toBe('monthly-weekday')
	})

	it('stops repeating, from the due date again', async () => {
		const wrapper = field({rrule: 'FREQ=DAILY', from: 'completion'})
		await choose(wrapper, '')
		expect(saved(wrapper)).toEqual([{rrule: '', repeat_from: 'due'}])
	})

	it('counts from the day the task is finished when that is ticked, keeping the rule', async () => {
		const wrapper = field({rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=FR'})
		expect(says(wrapper)).toBe('Every other Friday.')
		await wrapper.find('[data-repeat-from]').setValue(true)
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=FR', repeat_from: 'completion'}])
		await wrapper.setProps({from: 'completion'})
		expect(says(wrapper)).toBe('Every other Friday, counted from the day it is finished.')
		// Another choice keeps counting from there.
		await choose(wrapper, 'daily')
		expect(saved(wrapper).at(-1)).toEqual({rrule: 'FREQ=DAILY', repeat_from: 'completion'})
		// With no rule there is nothing to count.
		expect(field().find('[data-repeat-from]').exists()).toBe(false)
	})

	it('makes a rule of its own: so many weeks, on days, until a day', async () => {
		const wrapper = field()
		await choose(wrapper, 'custom')
		// Nothing is saved by opening the form. It starts as the week of the due date.
		expect(saved(wrapper)).toEqual([])
		const form = wrapper.find('[data-repeat-custom]')
		expect(form.find('[data-repeat-draft]').text()).toBe('Every Friday')

		await form.find('input[type="number"]').setValue('')
		expect(form.find('[data-repeat-draft]').text()).toBe('Say how often with a whole number, 1 or more.')
		await form.find('input[type="number"]').setValue(2)
		await form.find('input[type="checkbox"][value="MO"]').setValue(true)
		await form.find('[data-repeat-ends]').setValue('on')
		// What is still missing is said, each thing by its name.
		expect(form.find('[data-repeat-draft]').text()).toBe('Choose the day it ends on.')
		expect(form.find('button[type="submit"]').attributes('disabled')).toBeDefined()
		await form.find('input[type="date"]').setValue('2027-03-01')
		expect(form.find('[data-repeat-draft]').text()).toBe('Every other week on Monday and Friday, until 1 Mar 2027')
		await form.trigger('submit')
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,FR;UNTIL=20270301T235959', repeat_from: 'due'}])

		// As the server keeps it: the end of that day in Chicago, in UTC.
		await wrapper.setProps({rrule: 'FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,FR;UNTIL=20270302T055959Z'})
		expect(choice(wrapper)).toBe('custom')
		expect(says(wrapper)).toBe('Every other week on Monday and Friday, until 1 Mar 2027.')
		expect((wrapper.find('[data-repeat-custom] input[type="date"]').element as HTMLInputElement).value).toBe('2027-03-01')
	})

	it('makes a rule by months and by a number of times, and none without a day of the week', async () => {
		const wrapper = field()
		await choose(wrapper, 'custom')
		const form = wrapper.find('[data-repeat-custom]')
		await form.find('input[type="checkbox"][value="FR"]').setValue(false)
		expect(form.find('[data-repeat-draft]').text()).toBe('Choose at least one day.')
		expect(form.find('button[type="submit"]').attributes('disabled')).toBeDefined()
		await form.trigger('submit')
		expect(saved(wrapper)).toEqual([])

		await form.find('[data-repeat-unit]').setValue('MONTHLY')
		await form.find('input[type="number"]').setValue(3)
		expect(form.findAll('input[type="radio"]').map(radio => radio.element.parentElement!.textContent!.trim())).toEqual(['On the 18th', 'On the third Friday'])
		await form.findAll('input[type="radio"]')[1]!.trigger('change')
		await form.find('[data-repeat-ends]').setValue('after')
		await form.findAll('input[type="number"]')[1]!.setValue(4)
		expect(form.find('[data-repeat-draft]').text()).toBe('Every 3 months on the third Friday, 4 more times')
		await form.trigger('submit')
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=MONTHLY;INTERVAL=3;BYDAY=3FR;COUNT=4', repeat_from: 'due'}])
	})

	it('keeps the day of the month a rule has, though the due date says another', async () => {
		const wrapper = field({rrule: 'FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=1'})
		expect(choice(wrapper)).toBe('custom')
		const form = wrapper.find('[data-repeat-custom]')
		expect(form.findAll('input[type="radio"]').map(radio => radio.element.parentElement!.textContent!.trim())).toEqual(['On the 18th', 'On the third Friday', 'On the 1st'])
		expect((form.findAll('input[type="radio"]')[2]!.element as HTMLInputElement).checked).toBe(true)
		await form.trigger('submit')
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=1', repeat_from: 'due'}])
	})

	it('keeps a rule for months whole when the due date changes under the open form', async () => {
		const wrapper = field({rrule: 'FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=1'})
		// The due date moves to the 1st: what the rule has is now one of the usual offers, and still the one chosen.
		await wrapper.setProps({due: '2027-01-01'})
		const form = wrapper.find('[data-repeat-custom]')
		expect(form.findAll('input[type="radio"]').map(radio => `${radio.element.parentElement!.textContent!.trim()}${(radio.element as HTMLInputElement).checked ? ' ✓' : ''}`)).toEqual(['On the 1st ✓', 'On the first Friday'])
		await form.trigger('submit')
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=1', repeat_from: 'due'}])

		// A choice that is no longer offered gives way to the first that is, and the form says so.
		const other = field()
		await choose(other, 'custom')
		await other.find('[data-repeat-unit]').setValue('MONTHLY')
		await other.findAll('[data-repeat-custom] input[type="radio"]')[1]!.trigger('change')
		expect(other.find('[data-repeat-draft]').text()).toBe('Every month on the third Friday')
		await other.setProps({due: '2026-12-21'})
		expect(other.find('[data-repeat-draft]').text()).toBe('Every month on the 21st')
		await other.find('[data-repeat-custom]').trigger('submit')
		expect(saved(other)).toEqual([{rrule: 'FREQ=MONTHLY;BYMONTHDAY=21', repeat_from: 'due'}])
	})

	it('keeps the date a yearly rule names, and gives one without the date the task is due', async () => {
		// The task was moved to March by hand: its rule still says December.
		const moved = field({rrule: 'FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=18', due: '2027-03-10'})
		expect(says(moved)).toBe('Every year on 18 Dec.')
		await moved.find('[data-repeat-custom] input[type="number"]').setValue(2)
		expect(moved.find('[data-repeat-draft]').text()).toBe('Every other year on 18 Dec')
		await moved.find('[data-repeat-custom]').trigger('submit')
		expect(saved(moved)).toEqual([{rrule: 'FREQ=YEARLY;INTERVAL=2;BYMONTH=12;BYMONTHDAY=18', repeat_from: 'due'}])

		const made = field()
		await choose(made, 'custom')
		await made.find('[data-repeat-unit]').setValue('YEARLY')
		await made.find('[data-repeat-custom]').trigger('submit')
		expect(saved(made)).toEqual([{rrule: 'FREQ=YEARLY;BYMONTH=12;BYMONTHDAY=18', repeat_from: 'due'}])
	})

	it('says that a rule for a late date skips the months without one', () => {
		expect(says(field({rrule: 'FREQ=MONTHLY;BYMONTHDAY=30', due: '2026-12-30'}))).toBe('Every month on the 30th. Months without a 30th are skipped.')
		expect(says(field({rrule: 'FREQ=MONTHLY;BYMONTHDAY=-1', due: '2026-12-31'}))).toBe('Every month on the last day.')
	})

	it('says a rule it can\'t hold as it is written, and changes nothing by showing it', async () => {
		const wrapper = field({rrule: 'FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1'})
		expect(choice(wrapper)).toBe('kept')
		expect(choices(wrapper)[1]).toBe('A rule set elsewhere')
		expect(says(wrapper)).toBe('By a rule set elsewhere: FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1. It stays as it is until you choose another.')
		expect(wrapper.find('[data-repeat-custom]').exists()).toBe(false)
		await choose(wrapper, 'kept')
		expect(saved(wrapper)).toEqual([])
		// Another can be chosen in its place.
		await choose(wrapper, 'weekly')
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=WEEKLY;BYDAY=FR', repeat_from: 'due'}])
	})

	it('shows a repeat from the classic app, and makes a rule of it', async () => {
		const wrapper = field({classic: {after: 86_400 * 3, mode: 2}})
		expect(choice(wrapper)).toBe('classic')
		expect(choices(wrapper)[1]).toBe('Every 3 days, counted from the day it is finished (set in the classic app)')
		expect(says(wrapper)).toBe('Every 3 days, counted from the day it is finished. Choose a repeat here to replace it.')
		await choose(wrapper, 'custom')
		expect(wrapper.find('[data-repeat-draft]').text()).toBe('Every 3 days')
		await wrapper.find('[data-repeat-custom]').trigger('submit')
		expect(saved(wrapper)).toEqual([{rrule: 'FREQ=DAILY;INTERVAL=3', repeat_from: 'completion'}])
	})

	it('warns when the rule gives no next date', () => {
		expect(field({rrule: 'FREQ=WEEKLY;BYDAY=FR'}).find('[data-repeat-stalled]').exists()).toBe(false)
		const stalled = field({rrule: 'FREQ=WEEKLY;BYDAY=FR', stalled: true}).find('[data-repeat-stalled]')
		expect(stalled.attributes('role')).toBe('alert')
		expect(stalled.text()).toBe('This rule gives no next date from where the task is now. Completing the task will end the repeat. Change the rule or the due date.')
	})

	it('offers no new repeat to a task without a due date, and still lets one be taken off', async () => {
		const none = field({due: ''})
		expect(choices(none)).toEqual(['Doesn\'t repeat'])
		expect(none.text()).toContain('A task repeats once it has a due date.')

		const has = field({due: '', rrule: 'FREQ=DAILY'})
		expect(choices(has)).toEqual(['Doesn\'t repeat', 'Custom…'])
		expect(says(has)).toBe('Every day.')
		expect(has.find('[data-repeat-custom]').exists()).toBe(false)
		await choose(has, '')
		expect(saved(has)).toEqual([{rrule: '', repeat_from: 'due'}])
	})
})
