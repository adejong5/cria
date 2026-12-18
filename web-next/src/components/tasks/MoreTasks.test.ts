import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, mount} from '@vue/test-utils'
import {nextTick} from 'vue'
import MoreTasks from './MoreTasks.vue'

enableAutoUnmount(afterEach)

// A browser's observer says at once whether what it is given is in view;
// this one says it always is.
let observed = 0
beforeEach(() => {
	observed = 0
	vi.stubGlobal('IntersectionObserver', class {
		constructor(private readonly seen: (entries: {isIntersecting: boolean}[]) => void) {}
		observe() {
			observed++
			this.seen([{isIntersecting: true}])
		}
		unobserve() {}
		disconnect() {}
	})
})
afterEach(() => vi.unstubAllGlobals())

describe('the end of what is loaded', () => {
	it('loads the next part when it is in view, and again while it still is', async () => {
		const wrapper = mount(MoreTasks, {props: {more: true, loading: false}})
		await nextTick()
		expect(wrapper.emitted('load')).toHaveLength(1)
		await wrapper.setProps({loading: true})
		await wrapper.setProps({loading: false})
		expect(wrapper.emitted('load')).toHaveLength(2)
	})

	it('leaves it to the button after a load that failed', async () => {
		const wrapper = mount(MoreTasks, {props: {more: true, loading: false}})
		await nextTick()
		await wrapper.setProps({loading: true})
		await wrapper.setProps({loading: false, failed: true})
		expect(wrapper.emitted('load')).toHaveLength(1)
		expect(observed).toBe(1)

		await wrapper.find('button').trigger('click')
		expect(wrapper.emitted('load')).toHaveLength(2)
	})

	it('doesn\'t load by itself where the tasks couldn\'t be loaded to begin with', async () => {
		const wrapper = mount(MoreTasks, {props: {more: true, loading: false, failed: true}})
		await nextTick()
		expect(wrapper.emitted('load')).toBeUndefined()
	})
})
