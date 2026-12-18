import {describe, expect, it} from 'vitest'
import {styleOf} from './style'

describe('the shortcuts in use', () => {
	it('are what the account has chosen in the classic app', () => {
		expect(styleOf({quick_add_magic_mode: 'vikunja'})).toBe('vikunja')
		expect(styleOf({quick_add_magic_mode: 'todoist'})).toBe('todoist')
		expect(styleOf({quick_add_magic_mode: 'disabled'})).toBe('off')
	})

	it('are Todoist\'s until one is chosen', () => {
		expect(styleOf(null)).toBe('todoist')
		expect(styleOf(undefined)).toBe('todoist')
		expect(styleOf('vikunja')).toBe('todoist')
		expect(styleOf({quick_add_magic_mode: 'something else'})).toBe('todoist')
	})
})
