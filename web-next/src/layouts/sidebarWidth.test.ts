// @vitest-environment jsdom
import {beforeEach, describe, expect, it} from 'vitest'
import {fitSidebar, rereadSidebarWidth, SIDEBAR_DEFAULT, SIDEBAR_KEY, SIDEBAR_MAX, SIDEBAR_MIN, useSidebarWidth, widestSidebar} from '@/layouts/sidebarWidth'

beforeEach(() => {
	localStorage.clear()
	rereadSidebarWidth()
})

describe('fitSidebar', () => {
	it('keeps a width within the sidebar\'s limits, as a whole number', () => {
		expect(fitSidebar(300.4)).toBe(300)
		expect(fitSidebar(10)).toBe(SIDEBAR_MIN)
		expect(fitSidebar(5000)).toBe(SIDEBAR_MAX)
		expect(fitSidebar(450, 400)).toBe(400)
	})

	it('takes what is no number for the usual width', () => {
		expect(fitSidebar(Number.NaN)).toBe(SIDEBAR_DEFAULT)
		expect(fitSidebar(Number.POSITIVE_INFINITY)).toBe(SIDEBAR_DEFAULT)
	})
})

describe('widestSidebar', () => {
	it('leaves half of a small window to the page, and never goes under the sidebar\'s least', () => {
		expect(widestSidebar(2000)).toBe(SIDEBAR_MAX)
		expect(widestSidebar(800)).toBe(400)
		expect(widestSidebar(300)).toBe(SIDEBAR_MIN)
		expect(widestSidebar(0)).toBe(SIDEBAR_MAX)
	})
})

describe('useSidebarWidth', () => {
	it('starts with the usual width, and with what was kept on this device', () => {
		expect(useSidebarWidth().width.value).toBe(SIDEBAR_DEFAULT)

		localStorage.setItem(SIDEBAR_KEY, '320')
		rereadSidebarWidth()
		expect(useSidebarWidth().width.value).toBe(320)

		localStorage.setItem(SIDEBAR_KEY, 'wide')
		rereadSidebarWidth()
		expect(useSidebarWidth().width.value).toBe(SIDEBAR_DEFAULT)
	})

	it('shows a width without storing it, and stores it when it is kept', () => {
		const {width, show, keep} = useSidebarWidth()
		show(300)
		expect(width.value).toBe(300)
		expect(localStorage.getItem(SIDEBAR_KEY)).toBeNull()

		keep()
		expect(localStorage.getItem(SIDEBAR_KEY)).toBe('300')

		keep(9999)
		expect(width.value).toBe(SIDEBAR_MAX)
		expect(localStorage.getItem(SIDEBAR_KEY)).toBe(String(SIDEBAR_MAX))
	})

	it('stores nothing for the usual width', () => {
		const {width, keep, reset} = useSidebarWidth()
		keep(300)
		reset()
		expect(width.value).toBe(SIDEBAR_DEFAULT)
		expect(localStorage.getItem(SIDEBAR_KEY)).toBeNull()
	})

	it('follows what another tab kept', () => {
		const {width} = useSidebarWidth()
		window.dispatchEvent(new StorageEvent('storage', {key: SIDEBAR_KEY, newValue: '280'}))
		expect(width.value).toBe(280)
		window.dispatchEvent(new StorageEvent('storage', {key: SIDEBAR_KEY, newValue: null}))
		expect(width.value).toBe(SIDEBAR_DEFAULT)
	})

	it('shows what a small window has room for, and all that was kept when the window is wide again', () => {
		const inner = window.innerWidth
		const resize = (to: number) => {
			Object.defineProperty(window, 'innerWidth', {value: to, configurable: true})
			window.dispatchEvent(new Event('resize'))
		}
		try {
			resize(2000)
			const {width, most, keep} = useSidebarWidth()
			keep(460)

			resize(800)
			expect(most.value).toBe(400)
			expect(width.value).toBe(400)
			expect(localStorage.getItem(SIDEBAR_KEY)).toBe('460')

			resize(2000)
			expect(width.value).toBe(460)

			// Opened in a small window, what was kept is still all there.
			resize(800)
			rereadSidebarWidth()
			expect(width.value).toBe(400)
			resize(2000)
			expect(width.value).toBe(460)
		} finally {
			resize(inner)
		}
	})
})
