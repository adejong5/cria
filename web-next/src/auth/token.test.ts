import {describe, expect, it} from 'vitest'
import {isFresh, readToken} from '@/auth/token'
import {fromNow, makeToken} from '@/auth/testToken'

describe('readToken', () => {
	it('reads who a token is for and when it ends', () => {
		expect(readToken(makeToken({id: 7, exp: 2000000000}))).toEqual({userId: 7, expires: 2000000000})
	})

	it('is null for anything that isn\'t a user\'s token', () => {
		expect(readToken(null)).toBeNull()
		expect(readToken('')).toBeNull()
		expect(readToken('not.a.token')).toBeNull()
		expect(readToken('a.' + btoa('"text"') + '.c')).toBeNull()
		// A link share's token, which the classic app keeps in the same place.
		expect(readToken(makeToken({type: 2, exp: 2000000000}))).toBeNull()
	})
})

describe('isFresh', () => {
	it('is whether the token still works a margin from now', () => {
		const token = makeToken({exp: fromNow(60)})
		expect(isFresh(token)).toBe(true)
		expect(isFresh(token, 30)).toBe(true)
		expect(isFresh(token, 90)).toBe(false)
		expect(isFresh(makeToken({exp: fromNow(-1)}))).toBe(false)
		expect(isFresh(null)).toBe(false)
	})
})
