import {describe, expect, it} from 'vitest'
import {ApiProblem, sayProblem, toProblem, Unreachable} from '@/client/problem'

function answer(status: number, statusText = ''): Response {
	return new Response(null, {status, statusText})
}

describe('toProblem', () => {
	it('reads the API\'s problem document', () => {
		const problem = toProblem({title: 'Precondition Failed', status: 412, detail: 'Wrong username or password.', code: 1011}, answer(412))
		expect(problem).toBeInstanceOf(ApiProblem)
		expect(problem).toMatchObject({status: 412, message: 'Wrong username or password.', code: 1011, fields: []})
	})

	it('takes the status from the response, not from the body', () => {
		expect(toProblem({status: 200, detail: 'No.'}, answer(403))).toMatchObject({status: 403})
	})

	it('collects what is wrong with single fields', () => {
		const problem = toProblem({
			detail: 'validation failed',
			errors: [{message: 'expected length >= 8', location: 'body.password'}, {location: 'body.email'}, null, {message: '  '}],
		}, answer(422))
		expect(problem).toMatchObject({status: 422, fields: ['expected length >= 8']})
	})

	it('reads an older body with a `message`', () => {
		expect(toProblem({code: 1005, message: 'The user does not exist.'}, answer(404)))
			.toMatchObject({status: 404, message: 'The user does not exist.', code: 1005})
	})

	it('reads a proxy\'s plain text', () => {
		expect(toProblem(' Bad Gateway \n', answer(502))).toMatchObject({status: 502, message: 'Bad Gateway', code: undefined})
	})

	it('falls back on the status line, then on the status', () => {
		expect(toProblem({}, answer(404, 'Not Found'))).toMatchObject({message: 'Not Found'})
		expect(toProblem('', answer(404))).toMatchObject({message: 'HTTP 404'})
		expect(toProblem({detail: 7, code: '1011'}, answer(400))).toMatchObject({message: 'HTTP 400', code: undefined})
	})

	it('says the server can\'t be reached when there was no response', () => {
		const cause = new TypeError('NetworkError when attempting to fetch resource.')
		const problem = toProblem(cause, undefined)
		expect(problem).toBeInstanceOf(Unreachable)
		expect(problem.cause).toBe(cause)
	})

	it('says the same for anything that comes of a request that went out', () => {
		const sent = new Request('https://cria.example.com/api/v2/user')
		expect(toProblem(new Error('socket hang up'), undefined, sent)).toBeInstanceOf(Unreachable)
	})

	it('leaves a mistake of ours what it is, and a request given up on purpose', () => {
		const mistake = new RangeError('Invalid time value')
		expect(toProblem(mistake, undefined)).toBe(mistake)

		const givenUp = new DOMException('The operation was aborted.', 'AbortError')
		expect(toProblem(givenUp, undefined, new Request('https://cria.example.com/api/v2/user'))).toBe(givenUp)

		expect(toProblem('thrown as text', undefined)).toMatchObject({message: 'thrown as text'})
		expect(toProblem('thrown as text', undefined)).not.toBeInstanceOf(Unreachable)
	})

	it('leaves alone what is a problem already', () => {
		const known = new ApiProblem(412, 'Wrong username or password.', 1011)
		expect(toProblem(known, answer(500))).toBe(known)
		const away = new Unreachable(null)
		expect(toProblem(away, answer(500))).toBe(away)
	})
})

describe('sayProblem', () => {
	it('gives the server\'s sentence, and what is wrong with the fields', () => {
		expect(sayProblem(new ApiProblem(412, 'Wrong username or password.', 1011))).toBe('Wrong username or password.')
		expect(sayProblem(new ApiProblem(422, 'validation failed', undefined, ['expected length >= 8'])))
			.toBe('validation failed expected length >= 8')
	})

	it('doesn\'t pass on what a broken server says', () => {
		expect(sayProblem(new ApiProblem(500, 'pq: relation "tasks" does not exist'))).toBe('The server has a problem. Try again in a moment.')
		expect(sayProblem(new ApiProblem(502, 'Bad Gateway'))).toBe('The server has a problem. Try again in a moment.')
	})

	it('says to wait after too many tries', () => {
		expect(sayProblem(new ApiProblem(429, 'Too Many Requests'))).toBe('Too many tries. Wait a moment and try again.')
	})

	it('says when the server can\'t be reached', () => {
		expect(sayProblem(new Unreachable(null))).toBe('The server can\'t be reached. Check your connection and try again.')
	})

	it('has a sentence for anything else, or the one it is given', () => {
		expect(sayProblem(new Error('undefined is not a function'))).toBe('Something went wrong. Try again.')
		expect(sayProblem('?', 'Signing in didn\'t work. Try again.')).toBe('Signing in didn\'t work. Try again.')
	})
})
