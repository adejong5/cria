import {expect, type Locator, test} from '@playwright/test'
import {criaTaskScheduleRead, projectTasksList, tasksRead} from '../src/client/generated'
import {checkOff, days, fillSignIn, inboxOf, isPhone, newPerson, newTask, saved, signIn} from './support'

test('a task typed into the add bar is understood, shown, and gone once checked off', async ({page}) => {
	const {today} = days()
	const person = await newPerson()
	await signIn(page, person)

	// The sidebar's button on a desktop, the round one on a phone: the same name.
	await page.getByRole('button', {name: 'Add a task'}).click()
	const bar = page.getByRole('dialog', {name: 'Add a task'})
	await bar.getByRole('textbox').fill('Buy milk today !2')
	// What it understood, before anything is saved.
	await expect(bar.locator('[data-chip="due"]')).toContainText('Today')
	await expect(bar.locator('[data-chip="priority"]')).toBeVisible()
	await bar.getByRole('textbox').press('Enter')
	// The bar stays for the next one, empty again; this was the only one.
	await expect(bar.getByRole('textbox')).toHaveValue('')
	await bar.getByRole('button', {name: 'Close'}).click()
	await expect(bar).toHaveCount(0)

	const row = page.locator('li[data-task]', {hasText: 'Buy milk'})
	await expect(row).toBeVisible()
	await expect(row).not.toContainText('!2')

	// As the server has it: due today, with its priority, in the inbox.
	const inbox = await inboxOf(person)
	const kept = (await projectTasksList({client: person.client, path: {project: inbox}})).data
	expect(kept.items?.map(task => [task.title, task.due_date?.slice(0, 10), task.priority, task.done])).toEqual([['Buy milk', today, 3, false]])

	await saved(page, '/tasks/', () => checkOff(page, 'Buy milk'))
	await expect(row).toHaveCount(0)
	await expect(page.getByText('Task completed')).toBeVisible()

	// Also after a reload: it was saved, not only hidden.
	await page.reload()
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
	await expect(page.locator('li[data-task]', {hasText: 'Buy milk'})).toHaveCount(0)
})

test('a task checked off by mistake comes back with Undo', async ({page}) => {
	const {today} = days()
	const person = await newPerson()
	await newTask(person, await inboxOf(person), 'Water the plants', today)
	await signIn(page, person)

	const row = page.locator('li[data-task]', {hasText: 'Water the plants'})
	await expect(row).toBeVisible()
	await checkOff(page, 'Water the plants')
	await expect(row).toHaveCount(0)
	await page.getByRole('button', {name: 'Undo'}).click()
	await expect(row).toBeVisible()
	await expect(page.getByRole('checkbox', {name: 'Done: Water the plants'})).not.toBeChecked()
})

test('a repeating task moves on to its next day when it is checked off', async ({page}) => {
	const {today, tomorrow} = days()
	const person = await newPerson()
	const task = await newTask(person, await inboxOf(person), 'Take out the bins', today)
	await signIn(page, person)

	// Opened from the list, and set to repeat every day.
	await page.getByRole('link', {name: 'Take out the bins'}).click()
	const panel = page.getByRole('dialog', {name: 'Task'})
	await expect(panel.getByLabel('Title')).toHaveValue('Take out the bins')
	await saved(page, '/schedule', async () => {
		await panel.locator('select[data-field="repeat"]').selectOption('daily')
	})
	await expect(panel.locator('[data-repeat-says]')).toContainText(/every day/i)
	await panel.getByRole('button', {name: 'Close the task'}).click()
	await expect(panel).toHaveCount(0)

	await saved(page, '/tasks/', () => checkOff(page, 'Take out the bins'))
	// Not due today any more...
	await expect(page.locator('li[data-task]', {hasText: 'Take out the bins'})).toHaveCount(0)
	// ...but open, and due tomorrow.
	const after = (await tasksRead({client: person.client, path: {task}})).data
	expect([after.done, after.due_date?.slice(0, 10)]).toEqual([false, tomorrow])

	await page.goto('/inbox')
	const next = page.locator('li[data-task]', {hasText: 'Take out the bins'})
	// In its list it says the day it is due now.
	await expect(next).toContainText('Tomorrow')
	await expect(page.getByRole('checkbox', {name: 'Done: Take out the bins'})).not.toBeChecked()
})

test('a task opens from its address, also for someone who has to sign in first', async ({page}) => {
	const person = await newPerson()
	const task = await newTask(person, await inboxOf(person), 'Renew the passport')

	await page.goto(`/tasks/${task}`)
	await expect(page).toHaveURL(/\/login\?next=/)
	await fillSignIn(page, person)

	const panel = page.getByRole('dialog', {name: 'Task'})
	await expect(panel.getByLabel('Title')).toHaveValue('Renew the passport')
	await expect(page).toHaveURL(new RegExp(`/tasks/${task}$`))

	// And again, signed in already.
	await page.goto(`/tasks/${task}`)
	await expect(page.getByRole('dialog', {name: 'Task'}).getByLabel('Title')).toHaveValue('Renew the passport')
})

test('a task that isn\'t there says so', async ({page}) => {
	const person = await newPerson()
	await signIn(page, person)
	await page.goto('/tasks/99999999')
	await expect(page.getByRole('dialog', {name: 'Task'})).toContainText('This task does not exist')
})

test('a repeat typed into the add bar is read and saved with the task', async ({page}) => {
	const {today} = days()
	const person = await newPerson()
	await signIn(page, person)

	await page.getByRole('button', {name: 'Add a task'}).click()
	const bar = page.getByRole('dialog', {name: 'Add a task'})
	await bar.getByRole('textbox').fill('Water the plants every 2 days')
	await expect(bar.locator('[data-chip="due"]')).toContainText('Today')
	await expect(bar.locator('[data-chip="repeat"]')).toContainText('Every other day')
	await bar.getByRole('textbox').press('Enter')
	await expect(bar.getByRole('textbox')).toHaveValue('')
	await bar.getByRole('button', {name: 'Close'}).click()

	const row = page.locator('li[data-task]', {hasText: 'Water the plants'})
	await expect(row).toBeVisible()
	await expect(row).not.toContainText('every')

	// As the server has it: due today, repeating every other day.
	const inbox = await inboxOf(person)
	const kept = (await projectTasksList({client: person.client, path: {project: inbox}})).data.items ?? []
	expect(kept.map(task => [task.title, task.due_date?.slice(0, 10)])).toEqual([['Water the plants', today]])
	// The schedule is a request of its own, after the task is made.
	await expect.poll(async () => (await criaTaskScheduleRead({client: person.client, path: {task: kept[0]!.id!}})).data.rrule).toBe('FREQ=DAILY;INTERVAL=2')
})

test('checking off a task far down a long list leaves the page where it is', async ({page}) => {
	const person = await newPerson()
	const inbox = await inboxOf(person)
	// A few at a time: the server's database takes one writer at once.
	for (let from = 0; from < 40; from += 8) {
		await Promise.all(Array.from({length: 8}, (_, n) => newTask(person, inbox, `Task ${String(from + n).padStart(2, '0')}`)))
	}
	await signIn(page, person)
	await page.goto('/inbox')
	const rows = page.locator('li[data-task]')
	await expect(rows).toHaveCount(40)

	// The list scrolls in its own part of the page: the page itself has nothing to scroll.
	const pageAt = () => page.evaluate(() => [window.scrollY, document.documentElement.scrollHeight - document.documentElement.clientHeight])
	const main = page.locator('#main')
	const farDown = rows.nth(35)
	const title = (await farDown.getByRole('checkbox').getAttribute('aria-label'))!.replace('Done: ', '')
	await farDown.scrollIntoViewIfNeeded()
	const height = (await farDown.boundingBox())!.height
	const before = await main.evaluate(part => part.scrollTop)
	expect(before).toBeGreaterThan(0)
	expect(await pageAt()).toEqual([0, 0])

	await saved(page, '/tasks/', () => checkOff(page, title))
	await expect(rows).toHaveCount(39)
	expect(await pageAt()).toEqual([0, 0])
	// A row shorter, so at most a row further up.
	expect(Math.abs(await main.evaluate(part => part.scrollTop) - before)).toBeLessThanOrEqual(Math.ceil(height))
})

test('the box that adds a task has the microphone in it, and the full width where there is little room', async ({page}) => {
	// As on a server with a language model and speech-to-text: all the buttons there can be.
	await page.route('**/api/v2/ai', route => route.fulfill({json: {ready: true, speech: true}}))
	const person = await newPerson()
	await signIn(page, person)

	const form = page.locator('main form')
	const field = form.getByRole('textbox')
	const mic = form.getByRole('button', {name: 'Say it'})
	const add = form.getByRole('button', {name: 'Add', exact: true})
	const ai = form.getByRole('button', {name: 'Read it with AI'})
	const boxOf = async (of: Locator) => (await of.boundingBox())!

	async function micIsInside() {
		const box = await boxOf(field)
		const inside = await boxOf(mic)
		expect(inside.x).toBeGreaterThan(box.x)
		expect(inside.x + inside.width).toBeLessThanOrEqual(box.x + box.width)
		expect(inside.y).toBeGreaterThanOrEqual(box.y)
		expect(inside.y + inside.height).toBeLessThanOrEqual(box.y + box.height)
	}

	/** The box alone in its row, and the buttons below it once there is something in it. */
	async function isStacked() {
		await expect(mic).toBeVisible()
		const empty = await boxOf(field)
		const whole = await boxOf(form)
		expect(empty.width).toBe(whole.width)
		// To the pixel, give or take what a font or a zoom rounds differently.
		expect(Math.abs(whole.height - empty.height)).toBeLessThanOrEqual(1)
		await expect(add).toBeHidden()
		await micIsInside()

		await field.fill('Call the plumber about the kitchen sink tomorrow at 5pm')
		const typed = await boxOf(field)
		expect(typed.width).toBe(whole.width)
		expect(typed.height).toBeGreaterThan(empty.height)
		for (const button of [mic, ai, add]) {
			expect((await boxOf(button)).height).toBeGreaterThanOrEqual(44)
		}
		await micIsInside()
		expect((await boxOf(ai)).y).toBeGreaterThanOrEqual(typed.y + typed.height)
		expect((await boxOf(add)).y).toBeGreaterThanOrEqual(typed.y + typed.height)

		await field.press('Enter')
		await expect(field).toHaveValue('')
		await expect(add).toBeHidden()
	}

	if (isPhone(page)) {
		await isStacked()
		return
	}

	// A computer: one row, and a long line wraps clear of the microphone.
	await expect(mic).toBeVisible()
	const empty = await boxOf(field)
	await field.fill('Call the plumber about the kitchen sink and the bathroom tap and the garden hose tomorrow at 5pm')
	const long = await boxOf(field)
	expect(long.height).toBeGreaterThan(empty.height)
	expect(await field.evaluate(box => box.scrollWidth - box.clientWidth)).toBe(0)
	for (const button of [ai, add]) {
		const at = await boxOf(button)
		expect(at.x).toBeGreaterThan(long.x + long.width)
		expect(Math.abs(at.y + at.height - (long.y + long.height))).toBeLessThanOrEqual(1)
	}
	await micIsInside()

	// The calendar's day is a narrow column there.
	await page.getByRole('link', {name: 'Calendar'}).click()
	await expect(page.getByRole('heading', {level: 1, name: 'Calendar'})).toBeVisible()
	await isStacked()
})

test('lines pasted into the add bar become one, with the cursor after them', async ({page, context}) => {
	await context.grantPermissions(['clipboard-read', 'clipboard-write'])
	const person = await newPerson()
	await signIn(page, person)

	const field = page.locator('main form').getByRole('textbox')
	await field.fill('Milk and eggs')
	await field.evaluate((box: HTMLTextAreaElement) => box.setSelectionRange(5, 5))
	await page.evaluate(() => navigator.clipboard.writeText('bread\nbutter '))
	await field.press('ControlOrMeta+V')
	await expect(field).toHaveValue('Milk bread butter and eggs')
	expect(await field.evaluate((box: HTMLTextAreaElement) => box.selectionStart)).toBe('Milk bread butter '.length)
})
