import {describe, expect, it} from 'vitest'
import {apiBaseUrl, apiOrigin} from '@/client/apiUrl'

describe('apiOrigin', () => {
	it('is the page\'s origin when the server gave none', () => {
		expect(apiOrigin('', 'https://cria.example.com')).toBe('https://cria.example.com')
		expect(apiOrigin(undefined, 'https://cria.example.com')).toBe('https://cria.example.com')
		expect(apiOrigin('  ', 'https://cria.example.com')).toBe('https://cria.example.com')
	})

	it('is the server\'s public URL, without its last slash', () => {
		expect(apiOrigin('https://todo.example.com/', 'http://localhost:4174')).toBe('https://todo.example.com')
		expect(apiOrigin('https://example.com/cria//', 'http://localhost:4174')).toBe('https://example.com/cria')
	})
})

describe('apiBaseUrl', () => {
	it('ends in /api/v2', () => {
		expect(apiBaseUrl('', 'https://cria.example.com')).toBe('https://cria.example.com/api/v2')
		expect(apiBaseUrl('https://todo.example.com/', 'http://localhost:4174')).toBe('https://todo.example.com/api/v2')
	})
})
