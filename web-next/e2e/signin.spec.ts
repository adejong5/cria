import {expect, test} from '@playwright/test'
import {isPhone, newPerson, signIn} from './support'

test('signing in leads to Today, and signing out to the sign-in page', async ({page, request}) => {
	const person = await newPerson(request)
	await signIn(page, person)
	await expect(page).toHaveURL(/\/today$/)

	// Still signed in after a reload.
	await page.reload()
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()

	// On a phone, the button is on the More screen; on a desktop, in the sidebar.
	if (isPhone(page)) {
		await page.getByRole('link', {name: 'More'}).click()
	}
	await page.getByRole('button', {name: 'Sign out'}).click()
	await expect(page).toHaveURL(/\/login/)

	// And signed out it is: the app asks again.
	await page.goto('/today')
	await expect(page).toHaveURL(/\/login\?next=/)
})

test('a wrong password is said, and nobody is signed in', async ({page, request}) => {
	const person = await newPerson(request)
	await page.goto('/login')
	await page.getByLabel('Username or email').fill(person.username)
	await page.getByLabel('Password', {exact: true}).fill('not the password')
	await page.getByRole('button', {name: 'Sign in'}).click()
	await expect(page.getByText('Wrong username or password.')).toBeVisible()
	await expect(page).toHaveURL(/\/login/)
})

test('a screen that needs a sign-in asks for one, and leads on to it after', async ({page, request}) => {
	const person = await newPerson(request)
	await page.goto('/upcoming')
	await expect(page).toHaveURL(/\/login\?next=/)
	await page.getByLabel('Username or email').fill(person.username)
	await page.getByLabel('Password', {exact: true}).fill(person.password)
	await page.getByRole('button', {name: 'Sign in'}).click()
	await expect(page.getByRole('heading', {level: 1, name: 'Upcoming'})).toBeVisible()
})
