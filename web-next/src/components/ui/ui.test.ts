import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {mount} from '@vue/test-utils'
import CButton from '@/components/ui/CButton.vue'
import CChip from '@/components/ui/CChip.vue'
import CDialog from '@/components/ui/CDialog.vue'
import CMenu from '@/components/ui/CMenu.vue'
import CTextField from '@/components/ui/CTextField.vue'
import TaskCheckbox from '@/components/ui/TaskCheckbox.vue'
import CToasts from '@/components/ui/CToasts.vue'
import {TOAST_TIME, TOAST_TIME_WITH_ACTION, useToasts} from '@/components/ui/toasts'

describe('CButton', () => {
	it('is a plain button unless told to submit', () => {
		expect(mount(CButton, {slots: {default: 'Save'}}).attributes('type')).toBe('button')
		expect(mount(CButton, {props: {type: 'submit'}}).attributes('type')).toBe('submit')
	})

	it('takes no clicks while busy, and says so', () => {
		const button = mount(CButton, {props: {busy: true}, slots: {default: 'Saving'}})
		expect(button.attributes('disabled')).toBeDefined()
		expect(button.attributes('aria-busy')).toBe('true')
	})
})

describe('TaskCheckbox', () => {
	it('is a named checkbox that checks with one click', async () => {
		const box = mount(TaskCheckbox, {props: {label: 'Done: Water the plants', priority: 1}})
		const input = box.find('input')
		expect(input.attributes('type')).toBe('checkbox')
		expect(input.attributes('aria-label')).toBe('Done: Water the plants')

		await input.setValue(true)
		expect(box.emitted('update:modelValue')).toEqual([[true]])
	})

	it('wears the colour of its priority', () => {
		expect(mount(TaskCheckbox, {props: {label: 'x', priority: 1}}).html()).toContain('border-p1')
		expect(mount(TaskCheckbox, {props: {label: 'x'}}).html()).toContain('border-p4')
	})
})

describe('CTextField', () => {
	it('ties its label and hint to the field', () => {
		const field = mount(CTextField, {props: {label: 'Name', hint: 'Shown in the sidebar.'}})
		const input = field.find('input')
		expect(field.find('label').attributes('for')).toBe(input.attributes('id'))
		expect(field.find('#' + CSS.escape(input.attributes('aria-describedby')!)).text()).toBe('Shown in the sidebar.')
		expect(input.attributes('aria-invalid')).toBeUndefined()
	})

	it('says an error in the hint\'s place and marks the field', () => {
		const field = mount(CTextField, {props: {label: 'Name', hint: 'Shown in the sidebar.', error: 'A list needs a name.'}})
		const input = field.find('input')
		expect(input.attributes('aria-invalid')).toBe('true')
		expect(field.find('#' + CSS.escape(input.attributes('aria-describedby')!)).text()).toBe('A list needs a name.')
		expect(field.text()).not.toContain('Shown in the sidebar.')
	})
})

describe('CChip', () => {
	it('has a named button to remove it only when it can be removed', async () => {
		expect(mount(CChip, {slots: {default: 'Tomorrow'}}).find('button').exists()).toBe(false)

		const chip = mount(CChip, {props: {removeLabel: 'Remove the date'}, slots: {default: 'Tomorrow'}})
		expect(chip.find('button').attributes('aria-label')).toBe('Remove the date')
		await chip.find('button').trigger('click')
		expect(chip.emitted('remove')).toHaveLength(1)
	})
})

describe('CMenu', () => {
	const items = [{id: 'move', label: 'Move'}, {id: 'duplicate', label: 'Duplicate'}, {id: 'delete', label: 'Delete', danger: true}] as const

	function open() {
		return mount(CMenu, {props: {label: 'More', items}, attachTo: document.body})
	}

	const focused = () => document.activeElement?.textContent?.trim()

	it('opens on its first entry and says whether it is open', async () => {
		const menu = open()
		const trigger = menu.find('button[aria-haspopup="menu"]')
		expect(trigger.attributes('aria-expanded')).toBe('false')

		await trigger.trigger('click')
		await menu.vm.$nextTick()
		expect(trigger.attributes('aria-expanded')).toBe('true')
		expect(focused()).toBe('Move')
		menu.unmount()
	})

	it('moves with the arrow keys, around the ends, and with Home and End', async () => {
		const menu = open()
		await menu.find('button[aria-haspopup="menu"]').trigger('click')
		await menu.vm.$nextTick()

		await menu.trigger('keydown', {key: 'ArrowDown'})
		expect(focused()).toBe('Duplicate')
		await menu.trigger('keydown', {key: 'End'})
		expect(focused()).toBe('Delete')
		await menu.trigger('keydown', {key: 'ArrowDown'})
		expect(focused()).toBe('Move')
		await menu.trigger('keydown', {key: 'ArrowUp'})
		expect(focused()).toBe('Delete')
		await menu.trigger('keydown', {key: 'Home'})
		expect(focused()).toBe('Move')
		menu.unmount()
	})

	it('closes on Escape and returns to its button', async () => {
		const menu = open()
		const trigger = menu.find('button[aria-haspopup="menu"]')
		await trigger.trigger('click')
		await menu.vm.$nextTick()

		await menu.trigger('keydown', {key: 'Escape'})
		expect(trigger.attributes('aria-expanded')).toBe('false')
		expect(document.activeElement).toBe(trigger.element)
		menu.unmount()
	})

	it('says what was chosen, and closes', async () => {
		const menu = open()
		const trigger = menu.find('button[aria-haspopup="menu"]')
		await trigger.trigger('click')
		await menu.findAll('[role="menuitem"]')[1]!.trigger('click')

		expect(menu.emitted('choose')).toEqual([['duplicate']])
		expect(trigger.attributes('aria-expanded')).toBe('false')
		menu.unmount()
	})

	it('closes on a press elsewhere', async () => {
		const menu = open()
		const trigger = menu.find('button[aria-haspopup="menu"]')
		await trigger.trigger('click')

		document.body.dispatchEvent(new Event('pointerdown', {bubbles: true}))
		await menu.vm.$nextTick()
		expect(trigger.attributes('aria-expanded')).toBe('false')
		menu.unmount()
	})
})

describe('CDialog', () => {
	// The test page has no modal dialogs of its own: these stand in for the browser's.
	beforeEach(() => {
		HTMLDialogElement.prototype.showModal = function (this: HTMLDialogElement) {
			this.setAttribute('open', '')
		}
		HTMLDialogElement.prototype.close = function (this: HTMLDialogElement) {
			this.removeAttribute('open')
			this.dispatchEvent(new Event('close'))
		}
	})

	// Where the dialog is in the window, and a point beside it and one on its empty space.
	const box = new DOMRect(100, 100, 200, 200)
	const outside = {clientX: 10, clientY: 10}
	const inside = {clientX: 150, clientY: 250}

	function dialog(props: {stay?: boolean, side?: boolean} = {}) {
		const wrapper = mount(CDialog, {props: {title: 'Delete this list?', open: true, ...props}, slots: {default: '<input>'}, attachTo: document.body})
		wrapper.find('dialog').element.getBoundingClientRect = () => box
		return wrapper
	}

	it('opens and closes with its `open`, and is named by its title', async () => {
		const wrapper = dialog()
		const element = wrapper.find('dialog')
		expect(element.attributes('open')).toBeDefined()
		expect(wrapper.find('#' + CSS.escape(element.attributes('aria-labelledby')!)).text()).toBe('Delete this list?')

		await wrapper.setProps({open: false})
		expect(element.attributes('open')).toBeUndefined()
		wrapper.unmount()
	})

	it('says so when the browser closes it, and when its button does', async () => {
		const wrapper = dialog()
		wrapper.find('dialog').element.close()
		expect(wrapper.emitted('update:open')).toEqual([[false]])

		const second = dialog()
		await second.find('button[aria-label="Close"]').trigger('click')
		expect(second.emitted('update:open')).toEqual([[false]])
		wrapper.unmount()
		second.unmount()
	})

	it('closes on a click beside it', async () => {
		const wrapper = dialog()
		const element = wrapper.find('dialog')
		await element.trigger('pointerdown', outside)
		await element.trigger('click', outside)
		expect(wrapper.emitted('update:open')).toEqual([[false]])
		wrapper.unmount()
	})

	it('stays open when a press that began inside it ends beside it', async () => {
		const wrapper = dialog()
		await wrapper.find('input').trigger('pointerdown', inside)
		await wrapper.find('dialog').trigger('click', outside)
		expect(wrapper.emitted('update:open')).toBeUndefined()
		wrapper.unmount()
	})

	it('stays open on a click on its own empty space', async () => {
		const wrapper = dialog({side: true})
		const element = wrapper.find('dialog')
		await element.trigger('pointerdown', inside)
		await element.trigger('click', inside)
		expect(wrapper.emitted('update:open')).toBeUndefined()
		wrapper.unmount()
	})

	it('stays open on a click inside it', async () => {
		const wrapper = dialog()
		await wrapper.find('input').trigger('pointerdown')
		await wrapper.find('input').trigger('click')
		expect(wrapper.emitted('update:open')).toBeUndefined()
		wrapper.unmount()
	})

	it('with `stay`, takes no Escape key, however often', async () => {
		const wrapper = dialog({stay: true})
		for (let press = 0; press < 2; press++) {
			const key = new KeyboardEvent('keydown', {key: 'Escape', cancelable: true, bubbles: true})
			wrapper.find('input').element.dispatchEvent(key)
			expect(key.defaultPrevented).toBe(true)
		}
		wrapper.unmount()

		const plain = dialog()
		const key = new KeyboardEvent('keydown', {key: 'Escape', cancelable: true, bubbles: true})
		plain.find('input').element.dispatchEvent(key)
		expect(key.defaultPrevented).toBe(false)
		plain.unmount()
	})

	it('with `stay`, opens again when the browser closes it anyway', () => {
		const wrapper = dialog({stay: true})
		const element = wrapper.find('dialog')
		element.element.close()
		expect(element.attributes('open')).toBeDefined()
		expect(wrapper.emitted('update:open')).toBeUndefined()
		wrapper.unmount()
	})

	it('with `stay`, still closes by its button', async () => {
		const wrapper = dialog({stay: true})
		await wrapper.find('button[aria-label="Close"]').trigger('click')
		expect(wrapper.emitted('update:open')).toEqual([[false]])
		wrapper.unmount()
	})

	it('with `stay`, takes neither Escape nor a click beside it', async () => {
		const wrapper = dialog({stay: true})
		const element = wrapper.find('dialog')
		const cancel = new Event('cancel', {cancelable: true})
		element.element.dispatchEvent(cancel)
		expect(cancel.defaultPrevented).toBe(true)

		await element.trigger('pointerdown', outside)
		await element.trigger('click', outside)
		expect(wrapper.emitted('update:open')).toBeUndefined()
		wrapper.unmount()
	})
})

describe('toasts', () => {
	beforeEach(() => vi.useFakeTimers())
	afterEach(() => {
		const {toasts, dismiss} = useToasts()
		toasts.value.forEach(toast => dismiss(toast.id))
		vi.useRealTimers()
	})

	it('go away by themselves', () => {
		const {toasts, show} = useToasts()
		show('Saved')
		expect(toasts.value.map(toast => toast.text)).toEqual(['Saved'])

		vi.advanceTimersByTime(TOAST_TIME)
		expect(toasts.value).toEqual([])
	})

	it('stay longer with a button, which runs once and takes the toast away', () => {
		const {toasts, show, act} = useToasts()
		const undo = vi.fn()
		const id = show('Task completed', {action: {label: 'Undo', run: undo}})

		vi.advanceTimersByTime(TOAST_TIME)
		expect(toasts.value).toHaveLength(1)

		act(id)
		act(id)
		expect(undo).toHaveBeenCalledTimes(1)
		expect(toasts.value).toEqual([])

		vi.advanceTimersByTime(TOAST_TIME_WITH_ACTION)
		expect(undo).toHaveBeenCalledTimes(1)
	})

	it('stay while the pointer or the keyboard is on them, then take their whole time again', () => {
		const {toasts, show, hold, release} = useToasts()
		const id = show('Task completed', {action: {label: 'Undo', run: () => undefined}})

		vi.advanceTimersByTime(TOAST_TIME_WITH_ACTION - 1000)
		hold(id, 'pointer')
		vi.advanceTimersByTime(TOAST_TIME_WITH_ACTION * 10)
		expect(toasts.value).toHaveLength(1)

		release(id, 'pointer')
		vi.advanceTimersByTime(TOAST_TIME_WITH_ACTION - 1)
		expect(toasts.value).toHaveLength(1)
		vi.advanceTimersByTime(1)
		expect(toasts.value).toEqual([])
	})

	it('stay under the keyboard when the pointer passes over them and leaves', () => {
		const {toasts, show, hold, release} = useToasts()
		const id = show('Task completed', {action: {label: 'Undo', run: () => undefined}})

		hold(id, 'keyboard')
		hold(id, 'pointer')
		release(id, 'pointer')
		vi.advanceTimersByTime(TOAST_TIME_WITH_ACTION * 10)
		expect(toasts.value).toHaveLength(1)

		release(id, 'keyboard')
		vi.advanceTimersByTime(TOAST_TIME_WITH_ACTION)
		expect(toasts.value).toEqual([])
	})

	it('give the keyboard back to where it was when one goes away under it', async () => {
		const before = document.createElement('button')
		document.body.append(before)
		const wrapper = mount(CToasts, {attachTo: document.body})
		const undone = vi.fn()
		useToasts().show('Task completed', {action: {label: 'Undo', run: undone}})
		await wrapper.vm.$nextTick()

		before.focus()
		const undo = wrapper.findAll('button').find(button => button.text() === 'Undo')!
		undo.element.focus()
		undo.element.dispatchEvent(new FocusEvent('focusin', {relatedTarget: before, bubbles: true}))
		expect(document.activeElement).toBe(undo.element)

		await undo.trigger('click')
		expect(undone).toHaveBeenCalled()
		expect(wrapper.findAll('button')).toHaveLength(0)
		expect(document.activeElement).toBe(before)

		wrapper.unmount()
		before.remove()
	})

	it('mark a problem', () => {
		const {toasts, show} = useToasts()
		show('That didn\'t save.', {problem: true})
		expect(toasts.value[0]?.problem).toBe(true)
	})
})
