import {beforeEach, describe, expect, it} from 'vitest'
import {FOLDED_KEY, resetFolded, useFolded} from '@/lists/folded'

beforeEach(() => {
	localStorage.clear()
	resetFolded()
})

describe('useFolded', () => {
	it('folds a group and opens it again, and keeps that on the device', () => {
		const {folded, setFolded} = useFolded()
		setFolded(4, true)
		setFolded(9, true)
		expect([...folded.value]).toEqual([4, 9])
		expect(JSON.parse(localStorage.getItem(FOLDED_KEY)!)).toEqual([4, 9])

		setFolded(4, false)
		expect([...folded.value]).toEqual([9])

		resetFolded()
		expect([...useFolded().folded.value]).toEqual([9])
	})

	it('changes nothing when a group is already as asked', () => {
		const {folded, setFolded} = useFolded()
		setFolded(4, true)
		const before = folded.value
		setFolded(4, true)
		setFolded(5, false)
		expect(folded.value).toBe(before)
	})

	it('follows another tab', () => {
		const {folded} = useFolded()
		window.dispatchEvent(new StorageEvent('storage', {key: FOLDED_KEY, newValue: '[7]'}))
		expect([...folded.value]).toEqual([7])
	})

	it('takes anything unreadable in storage for nothing folded', () => {
		for (const stored of ['{', '"all"', '{"4": true}', '[4, "x", null]']) {
			localStorage.setItem(FOLDED_KEY, stored)
			resetFolded()
			expect([...useFolded().folded.value]).toEqual(stored.startsWith('[') ? [4] : [])
		}
	})
})
