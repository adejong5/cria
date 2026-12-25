import {createHash, randomBytes} from 'node:crypto'
import {expect, test, type Page} from '@playwright/test'
import {oauthToken, userShow} from '../src/client/generated'
import {createClient, createConfig} from '../src/client/generated/client'
import {ADDRESS} from './address'
import {fillSignIn, newPerson} from './support'

// An app asks to be signed in: it opens the site in a browser, the person
// signs in and agrees, and the browser goes back to the app with a code.
// The app here is this test: it waits at an address of this computer.

const WAITING_AT = 'http://localhost:9/signed-in'

/** What the app keeps to itself, and what it sends along of it. */
function proof(): {verifier: string, challenge: string} {
	const verifier = randomBytes(32).toString('base64url')
	return {verifier, challenge: createHash('sha256').update(verifier).digest('base64url')}
}

function asking(challenge: string, state: string, waitingAt = WAITING_AT): string {
	return '/oauth/authorize?' + new URLSearchParams({
		response_type: 'code',
		client_id: 'e2e',
		redirect_uri: waitingAt,
		state,
		code_challenge: challenge,
		code_challenge_method: 'S256',
	}).toString()
}

/** Stands where the app waits, and gives the address the browser came back with. */
async function cameBack(page: Page): Promise<() => URL> {
	let address = ''
	await page.route(WAITING_AT + '**', route => {
		address = route.request().url()
		return route.fulfill({contentType: 'text/html', body: '<h1>Back in the app</h1>'})
	})
	return () => new URL(address)
}

test('an app is signed in once the person has signed in here and agreed', async ({page}) => {
	const person = await newPerson()
	const {verifier, challenge} = proof()
	const back = await cameBack(page)

	const answered = await page.goto(asking(challenge, 'state-1'))
	// No other site gets to show this page inside one of its own, with its button under a finger.
	expect(answered?.headers()['content-security-policy']).toBe('frame-ancestors \'none\'')
	expect(answered?.headers()['x-frame-options']).toBe('DENY')
	// Nobody is signed in here: that comes first, and leads on.
	await expect(page).toHaveURL(/\/login\?next=/)
	await fillSignIn(page, person)

	await expect(page.getByRole('heading', {level: 1, name: 'Sign in to a program?'})).toBeVisible()
	await expect(page.getByText(person.username)).toBeVisible()
	await page.getByRole('button', {name: 'Sign in to the program'}).click()
	await expect(page.getByRole('heading', {name: 'Back in the app'})).toBeVisible()

	const answer = back()
	expect(answer.searchParams.get('state')).toBe('state-1')
	const code = answer.searchParams.get('code')
	expect(code).toBeTruthy()

	// The code is the app's sign-in: with what it kept to itself, and only once.
	const nobody = createClient(createConfig({baseUrl: `${ADDRESS}/api/v2`, throwOnError: true}))
	const grant = {grant_type: 'authorization_code', code: code!, client_id: 'e2e', redirect_uri: WAITING_AT, code_verifier: verifier}
	const {data} = await oauthToken({client: nobody, body: grant})
	expect(data.refresh_token).toBeTruthy()
	const app = createClient(createConfig({baseUrl: `${ADDRESS}/api/v2`, throwOnError: true, headers: {Authorization: `Bearer ${data.access_token}`}}))
	expect((await userShow({client: app})).data.username).toBe(person.username)
	await expect(oauthToken({client: nobody, body: grant})).rejects.toBeTruthy()
})

test('an app gets nothing when the person says no', async ({page}) => {
	const person = await newPerson()
	const back = await cameBack(page)
	await page.goto('/login')
	await fillSignIn(page, person)
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()

	// Signed in already: the question comes at once, and nothing is given before it is answered.
	await page.goto(asking(proof().challenge, 'state-2'))
	await page.getByRole('button', {name: 'Don\'t sign in'}).click()
	await expect(page.getByRole('heading', {name: 'Back in the app'})).toBeVisible()
	expect(back().searchParams.get('error')).toBe('access_denied')
	expect(back().searchParams.get('code')).toBeNull()
	expect(back().searchParams.get('state')).toBe('state-2')
})

test('a link that leads back to another site is refused', async ({page}) => {
	const person = await newPerson()
	await page.goto('/login')
	await fillSignIn(page, person)
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()

	await page.goto(asking(proof().challenge, 's', 'https://example.com/take'))
	await expect(page.getByText('Nothing was signed in')).toBeVisible()
	await expect(page.getByRole('button', {name: /^Sign in to the/})).toHaveCount(0)
})
