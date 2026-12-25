import {describe, expect, it} from 'vitest'
import {micRefusedWords} from '@/tasks/dictation'

describe('a microphone that was not allowed', () => {
	it('is allowed again in the browser\'s settings, in a browser', () => {
		expect(micRefusedWords(false)).toContain('browser\'s settings')
	})

	it('is allowed again in the phone\'s settings, in the Android app', () => {
		expect(micRefusedWords(true)).toContain('phone\'s settings')
		expect(micRefusedWords(true)).not.toContain('browser')
	})

	it('speaks of the browser in the build a server serves', () => {
		expect(micRefusedWords()).toBe(micRefusedWords(false))
	})
})
