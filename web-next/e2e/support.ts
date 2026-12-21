import {expect, type Page} from '@playwright/test'
import {
	authLogin,
	authRegister,
	projectsCreate,
	tasksCreate,
	userShow,
} from '../src/client/generated'
import {type Client, createClient, createConfig} from '../src/client/generated/client'
import {ADDRESS} from './address'

// What the tests share: a person of their own for each, and the API for
// what a test needs to be there before it starts. The API is called with
// the app's own generated client: a route or a field that is renamed is a
// type error here too.

export interface Person {
	username: string
	password: string
	/** The API as this person: handed to the generated client's functions as `client`. */
	client: Client
}

function apiClient(token?: string): Client {
	return createClient(createConfig({
		baseUrl: `${ADDRESS}/api/v2`,
		throwOnError: true,
		headers: token ? {Authorization: `Bearer ${token}`} : {},
	}))
}

let signUps = 0

/** Signs up someone new, with nothing but their inbox. */
export async function newPerson(): Promise<Person> {
	const username = `e2e${Date.now().toString(36)}${process.pid}n${signUps++}`
	const password = 'a long password'
	const nobody = apiClient()
	await authRegister({client: nobody, body: {username, email: `${username}@example.com`, password}})
	const {data} = await authLogin({client: nobody, body: {username, password}})
	expect(data.token, 'signing in gives a token').toBeTruthy()
	return {username, password, client: apiClient(data.token)}
}

/** Signs in through the sign-in page, as a person does. */
export async function signIn(page: Page, person: Person): Promise<void> {
	await page.goto('/login')
	await fillSignIn(page, person)
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
}

/** Fills in the sign-in page that is shown and sends it: where that leads is the test's to say. */
export async function fillSignIn(page: Page, person: Person, password = person.password): Promise<void> {
	await page.getByLabel('Username or email').fill(person.username)
	await page.getByLabel('Password', {exact: true}).fill(password)
	await page.getByRole('button', {name: 'Sign in'}).click()
}

/** Whether the window is a phone's: the navigation is at the bottom there, and there is no sidebar. */
export function isPhone(page: Page): boolean {
	return (page.viewportSize()?.width ?? 0) < 768
}

/** A list of the person's, made through the API. */
export async function newList(person: Person, title: string): Promise<number> {
	return (await projectsCreate({client: person.client, body: {title}})).data.id!
}

/** A task in a list, made through the API. `due` is a day, as `2030-01-31`: the task is due that day, at no time. */
export async function newTask(person: Person, list: number, title: string, due?: string): Promise<number> {
	const made = await tasksCreate({client: person.client, path: {project: list}, body: {title, ...(due ? {due_date: `${due}T00:00:00Z`} : {})}})
	return made.data.id!
}

/** The person's inbox: the list they have from the start. */
export async function inboxOf(person: Person): Promise<number> {
	return (await userShow({client: person.client})).data.settings!.default_project_id!
}

/**
 * Today and tomorrow (UTC, as the server and the browser are here), as
 * `2030-01-31`. Read once, at the start of a test: asked again later, the
 * day could be the next one.
 */
export function days(): {today: string, tomorrow: string} {
	const now = Date.now()
	const day = (from: number) => new Date(now + from * 86_400_000).toISOString().slice(0, 10)
	return {today: day(0), tomorrow: day(1)}
}

/** The titles of the tasks on the page, in the order they are shown. */
export async function shownTasks(page: Page): Promise<string[]> {
	await page.locator('li[data-task] a').first().waitFor()
	return page.locator('li[data-task]').evaluateAll(rows => rows.map(row => row.querySelector('a')?.textContent?.trim() ?? ''))
}

/** Checks a task off, as a person does: by its round mark. */
export async function checkOff(page: Page, title: string): Promise<void> {
	// The checkbox itself is there for screen readers only: the mark around it is what is tapped.
	await page.locator('label', {has: page.getByRole('checkbox', {name: `Done: ${title}`, exact: true})}).click()
}

/**
 * Does something, and waits until the server has taken the change it leads
 * to. The page shows a change before it is sent: a reload, or a look at
 * the API, right after could come before the server has it. `address` is
 * part of the address the change goes to.
 */
export async function saved(page: Page, address: string, change: () => Promise<void>): Promise<void> {
	const taken = page.waitForResponse(answer => answer.request().method() !== 'GET' && answer.url().includes(address) && answer.ok())
	await change()
	await taken
}
