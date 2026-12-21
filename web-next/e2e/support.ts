import {type APIRequestContext, expect, type Page} from '@playwright/test'

// What the tests share: a person of their own for each, and the API for
// what a test needs to be there before it starts.

export interface Person {
	username: string
	password: string
	token: string
	/** The API as this person: `path` is below /api/v2. */
	api<Got = unknown>(method: string, path: string, body?: unknown): Promise<Got>
}

let made = 0

/** Signs up someone new, with nothing but their inbox. */
export async function newPerson(request: APIRequestContext): Promise<Person> {
	const username = `e2e${Date.now().toString(36)}${process.pid}n${made++}`
	const password = 'a long password'
	const signedUp = await request.post('/api/v2/register', {data: {username, email: `${username}@example.com`, password}})
	expect(signedUp.ok(), `signing up: ${signedUp.status()} ${await signedUp.text().catch(() => '')}`).toBe(true)
	const signedIn = await request.post('/api/v2/login', {data: {username, password}})
	expect(signedIn.ok(), `signing in: ${signedIn.status()}`).toBe(true)
	const {token} = await signedIn.json() as {token: string}
	return {
		username,
		password,
		token,
		async api<Got>(method: string, path: string, body?: unknown): Promise<Got> {
			const answer = await request.fetch(`/api/v2${path}`, {method, data: body, headers: {Authorization: `Bearer ${token}`}})
			expect(answer.ok(), `${method} ${path}: ${answer.status()} ${await answer.text().catch(() => '')}`).toBe(true)
			return (answer.status() === 204 ? undefined : await answer.json()) as Got
		},
	}
}

/** Signs in through the sign-in page, as a person does. */
export async function signIn(page: Page, person: Person): Promise<void> {
	await page.goto('/login')
	await page.getByLabel('Username or email').fill(person.username)
	await page.getByLabel('Password', {exact: true}).fill(person.password)
	await page.getByRole('button', {name: 'Sign in'}).click()
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
}

/** Whether the window is a phone's: the navigation is at the bottom there, and there is no sidebar. */
export function isPhone(page: Page): boolean {
	return (page.viewportSize()?.width ?? 0) < 768
}

interface Made {
	id: number
}

/** A list of the person's, made through the API. */
export async function newList(person: Person, title: string): Promise<number> {
	return (await person.api<Made>('POST', '/projects', {title})).id
}

/** A task in a list, made through the API. `due` is a day, as `2030-01-31`: the task is due that day, at no time. */
export async function newTask(person: Person, list: number, title: string, due?: string): Promise<number> {
	return (await person.api<Made>('POST', `/projects/${list}/tasks`, {title, ...(due ? {due_date: `${due}T00:00:00Z`} : {})})).id
}

/** The person's inbox: the list they have from the start. */
export async function inboxOf(person: Person): Promise<number> {
	const {settings} = await person.api<{settings: {default_project_id: number}}>('GET', '/user')
	return settings.default_project_id
}

/** A day, counted from today (UTC, as the server and the browser are here), as `2030-01-31`. */
export function day(fromToday = 0): string {
	return new Date(Date.now() + fromToday * 86_400_000).toISOString().slice(0, 10)
}

/** The titles of the tasks on the page, in the order they are shown. */
export async function shownTasks(page: Page): Promise<string[]> {
	return page.locator('li[data-task] a').first().waitFor().then(() => page.locator('li[data-task]').evaluateAll(rows => rows.map(row => row.querySelector('a')?.textContent?.trim() ?? '')))
}

/** Checks a task off, as a person does: by its round mark. */
export async function checkOff(page: Page, title: string): Promise<void> {
	// The checkbox itself is there for screen readers only: the mark around it is what is tapped.
	await page.locator('label', {has: page.getByRole('checkbox', {name: `Done: ${title}`, exact: true})}).click()
}
