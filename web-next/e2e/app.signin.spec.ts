import {expect, test} from '@playwright/test'
import {ADDRESS, APP_ADDRESS} from './address'
import {fillSignIn, newPerson} from './support'

// The build for the Android app: its pages don't come from the server, so
// it asks where the server is, and signs in on the server's own site.

test('the app asks for its server, signs in on the server\'s site, and stays signed in', async ({page}) => {
	const person = await newPerson()

	// Whatever is opened first, the app has no server yet.
	await page.goto('/today')
	await expect(page).toHaveURL(`${APP_ADDRESS}/server`)
	await page.getByLabel('Server address').fill('two words')
	await page.getByRole('button', {name: 'Continue'}).click()
	await expect(page.getByText('This is not an address.')).toBeVisible()
	// Something that answers, and is no Cria server: this build's own address.
	await page.getByLabel('Server address').fill(APP_ADDRESS)
	await page.getByRole('button', {name: 'Continue'}).click()
	await expect(page.getByText('it is not a Cria server')).toBeVisible()
	await page.getByLabel('Server address').fill(ADDRESS + '/')
	await page.getByRole('button', {name: 'Continue'}).click()

	// The sign-in itself is the server's: its page, in the browser.
	await expect(page.getByText(ADDRESS, {exact: true})).toBeVisible()
	await page.getByRole('button', {name: 'Sign in'}).click()
	await expect(page).toHaveURL(new RegExp(`^${ADDRESS}/login\\?next=`))
	await fillSignIn(page, person)
	// From a loopback address, as in a run, the server's page calls the asker a program.
	await page.getByRole('button', {name: 'Sign in to the program'}).click()

	// Back in the app, signed in, with nothing of the sign-in left in the address.
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
	await expect(page).toHaveURL(`${APP_ADDRESS}/today`)

	// The app's requests go to the server, and are let in from here.
	await page.getByRole('link', {name: 'More'}).click()
	await expect(page.getByRole('button', {name: 'Sign out'})).toBeVisible()

	// A token runs out after minutes: without one, the app continues with what it keeps.
	const kept = await page.evaluate(() => {
		localStorage.removeItem('token')
		return localStorage.getItem('cria.refresh')
	})
	expect(kept).toBeTruthy()
	await page.goto('/today')
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
	// What continued it was swapped for a new one.
	expect(await page.evaluate(() => localStorage.getItem('cria.refresh'))).not.toBe(kept)

	await page.getByRole('link', {name: 'More'}).click()
	await page.getByRole('button', {name: 'Sign out'}).click()
	await expect(page.getByText('You are signed out.')).toBeVisible()
	expect(await page.evaluate(() => localStorage.getItem('cria.refresh'))).toBeNull()
	// And signed out it is.
	await page.goto('/today')
	await expect(page).toHaveURL(new RegExp(`^${APP_ADDRESS}/login`))
})

test('saying no on the server\'s page signs nobody in', async ({page}) => {
	const person = await newPerson()
	await page.goto('/')
	await page.getByLabel('Server address').fill(ADDRESS)
	await page.getByRole('button', {name: 'Continue'}).click()
	await page.getByRole('button', {name: 'Sign in'}).click()
	await fillSignIn(page, person)
	await page.getByRole('button', {name: 'Don\'t sign in'}).click()
	await expect(page.getByText('Nothing was signed in.')).toBeVisible()
	await expect(page).toHaveURL(new RegExp(`^${APP_ADDRESS}/login`))
})
