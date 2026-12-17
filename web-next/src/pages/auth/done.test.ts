import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {createMemoryHistory, createRouter} from 'vue-router'
import {setupClient} from '@/client/http'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import {useToasts} from '@/components/ui/toasts'
import {done} from '@/pages/auth/done'

const page = {render: () => null}

function router() {
	return createRouter({
		history: createMemoryHistory(),
		routes: [{path: '/', component: page}, {path: '/login', name: 'login', component: page}, {path: '/confirm-email', component: page}],
	})
}

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	// A server that knows the person, and has no session to continue for anyone else.
	vi.stubGlobal('fetch', vi.fn(async (input: Request) => new URL(input.url).pathname.endsWith('/user')
		? new Response(JSON.stringify({id: 1, username: 'robin'}), {status: 200, headers: {'Content-Type': 'application/json'}})
		: new Response(JSON.stringify({status: 401, detail: 'No refresh token provided.'}), {status: 401, headers: {'Content-Type': 'application/problem+json'}})))
})

afterEach(() => {
	vi.unstubAllGlobals()
	const {toasts, dismiss} = useToasts()
	toasts.value.forEach(toast => dismiss(toast.id))
})

describe('done', () => {
	it('leads someone signed out to the sign-in page, which says it', async () => {
		await startSession()
		const going = router()
		await going.push('/confirm-email')

		await done(going, 'email-confirmed', 'Your email address is confirmed.')

		expect(going.currentRoute.value.fullPath).toBe('/login?notice=email-confirmed')
		expect(useToasts().toasts.value).toEqual([])
	})

	it('tells someone signed in on the start page', async () => {
		localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
		await startSession()
		const going = router()
		await going.push('/confirm-email')

		await done(going, 'email-confirmed', 'Your email address is confirmed.')

		expect(going.currentRoute.value.fullPath).toBe('/')
		expect(useToasts().toasts.value.map(toast => toast.text)).toEqual(['Your email address is confirmed.'])
	})
})
