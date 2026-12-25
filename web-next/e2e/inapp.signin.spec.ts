import {expect, test} from '@playwright/test'
import {ADDRESS} from './address'
import {fillSignIn, newPerson} from './support'

// The build for the Android app under the origin it has inside the app,
// https://localhost: what the server lets in from there, and the sign-in
// with the app's own link. The app's native part is not here: where it
// would take the link, the test does.

const IN_APP = 'https://localhost'

test('from the app\'s own origin, the app signs in and the server lets its requests in', async ({page}) => {
	const person = await newPerson()

	// What the server answered the app's requests with.
	const answers: {path: string, allowOrigin: string | undefined, allowCredentials: string | undefined}[] = []
	// Reading an answer's headers takes a moment: each reading is waited for before the answers are looked at.
	const reading: Promise<void>[] = []
	page.on('response', response => {
		reading.push((async () => {
			if (!response.url().startsWith(`${ADDRESS}/api/`) || (await response.request().allHeaders()).origin !== IN_APP) {
				return
			}
			const headers = await response.allHeaders()
			answers.push({path: new URL(response.url()).pathname, allowOrigin: headers['access-control-allow-origin'], allowCredentials: headers['access-control-allow-credentials']})
		})())
	})
	// A request the browser kept from the app shows here: one the server didn't let in.
	const failed: string[] = []
	page.on('requestfailed', request => failed.push(`${request.method()} ${request.url()}`))

	await page.goto('/')
	expect(await page.evaluate(() => window.location.origin)).toBe(IN_APP)
	await expect(page).toHaveURL(`${IN_APP}/server`)

	// Plain http that is not this device: the browser inside the app wouldn't go there, and the app says so.
	await page.getByLabel('Server address').fill('http://192.168.1.5:3456')
	await page.getByRole('button', {name: 'Continue'}).click()
	await expect(page.getByText('only over https')).toBeVisible()

	// The test's server is on this device, which a page that came over https may reach.
	await page.getByLabel('Server address').fill(ADDRESS)
	await page.getByRole('button', {name: 'Continue'}).click()
	await page.getByRole('button', {name: 'Sign in'}).click()

	// On the server's site, asked for by the app under its name, with its own link to come back to.
	await expect(page).toHaveURL(new RegExp(`^${ADDRESS}/login\\?next=`))
	const asked = new URL(new URL(page.url()).searchParams.get('next') ?? '', ADDRESS).searchParams
	expect(asked.get('client_id')).toBe('cria-app')
	expect(asked.get('redirect_uri')).toBe('vikunja-cria://signed-in')
	await fillSignIn(page, person)
	await expect(page.getByRole('heading', {level: 1, name: 'Sign in to the app?'})).toBeVisible()
	await page.getByRole('button', {name: 'Sign in to the app'}).click()

	// No app is here to open: the page keeps the link, and the test follows it as the app would (src/app/shell.ts).
	const back = await page.getByRole('link', {name: 'Open the app'}).getAttribute('href')
	expect(back).toMatch(/^vikunja-cria:\/\/signed-in\?code=/)
	await page.goto(`${IN_APP}/signed-in${new URL(back ?? '').search}`)

	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
	await expect(page).toHaveURL(`${IN_APP}/today`)
	await page.getByRole('link', {name: 'More'}).click()
	await expect(page.getByRole('button', {name: 'Sign out'})).toBeVisible()

	// Every request of the app was let in, by its origin, and none with the word that credentials may come along.
	await Promise.all(reading)
	expect(failed.filter(request => request.includes(`${ADDRESS}/api/`))).toEqual([])
	expect(answers.map(answer => answer.path)).toEqual(expect.arrayContaining(['/api/v2/cria/info', '/api/v2/oauth/token', '/api/v2/user']))
	for (const answer of answers) {
		expect(answer.allowOrigin, answer.path).toBe(IN_APP)
		expect(answer.allowCredentials, answer.path).toBeUndefined()
	}

	// The sign-in is continued with what the app keeps, for this server.
	const kept = await page.evaluate(() => {
		localStorage.removeItem('token')
		return localStorage.getItem('cria.refresh')
	})
	expect((JSON.parse(kept ?? 'null') as {server: string}).server).toBe(ADDRESS)
	await page.goto(`${IN_APP}/today`)
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
})
