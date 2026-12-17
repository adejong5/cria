import {describe, expect, it} from 'vitest'
import {webAddress} from '@/auth/webAddress'

describe('webAddress', () => {
	it('takes a web address as it is', () => {
		expect(webAddress('https://id.example.com/logout?id_token_hint=abc&post_logout_redirect_uri=https%3A%2F%2Ftodo.example.com%2F'))
			.toBe('https://id.example.com/logout?id_token_hint=abc&post_logout_redirect_uri=https%3A%2F%2Ftodo.example.com%2F')
		expect(webAddress('http://127.0.0.1:8097/end')).toBe('http://127.0.0.1:8097/end')
	})

	it('takes nothing else', () => {
		for (const value of ['javascript:alert(1)', 'data:text/html,hello', '/logout', 'id.example.com', '', undefined, null, 7]) {
			expect(webAddress(value), String(value)).toBe('')
		}
	})
})
