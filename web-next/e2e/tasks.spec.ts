import {expect, test} from '@playwright/test'
import {checkOff, days, fillSignIn, inboxOf, newPerson, newTask, saved, signIn} from './support'

test('a task typed into the add bar is understood, shown, and gone once checked off', async ({page, request}) => {
	const {today} = days()
	const person = await newPerson(request)
	await signIn(page, person)

	// The sidebar's button on a desktop, the round one on a phone: the same name.
	await page.getByRole('button', {name: 'Add a task'}).click()
	const bar = page.getByRole('dialog', {name: 'Add a task'})
	await bar.getByRole('textbox').fill('Buy milk today !3')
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
	await expect(row).not.toContainText('!3')

	// As the server has it: due today, with its priority, in the inbox.
	const inbox = await inboxOf(person)
	const kept = await person.api<{items: {title: string, due_date: string, priority: number, done: boolean}[]}>('GET', `/projects/${inbox}/tasks`)
	expect(kept.items.map(task => [task.title, task.due_date.slice(0, 10), task.priority, task.done])).toEqual([['Buy milk', today, 3, false]])

	await saved(page, '/tasks/', () => checkOff(page, 'Buy milk'))
	await expect(row).toHaveCount(0)
	await expect(page.getByText('Task completed')).toBeVisible()

	// Also after a reload: it was saved, not only hidden.
	await page.reload()
	await expect(page.getByRole('heading', {level: 1, name: 'Today'})).toBeVisible()
	await expect(page.locator('li[data-task]', {hasText: 'Buy milk'})).toHaveCount(0)
})

test('a task checked off by mistake comes back with Undo', async ({page, request}) => {
	const {today} = days()
	const person = await newPerson(request)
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

test('a repeating task moves on to its next day when it is checked off', async ({page, request}) => {
	const {today, tomorrow} = days()
	const person = await newPerson(request)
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
	const after = await person.api<{done: boolean, due_date: string}>('GET', `/tasks/${task}`)
	expect([after.done, after.due_date.slice(0, 10)]).toEqual([false, tomorrow])

	await page.goto('/upcoming')
	const next = page.locator('li[data-task]', {hasText: 'Take out the bins'})
	await expect(next).toBeVisible()
	await expect(page.getByRole('checkbox', {name: 'Done: Take out the bins'})).not.toBeChecked()
})

test('a task opens from its address, also for someone who has to sign in first', async ({page, request}) => {
	const person = await newPerson(request)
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

test('a task that isn\'t there says so', async ({page, request}) => {
	const person = await newPerson(request)
	await signIn(page, person)
	await page.goto('/tasks/99999999')
	await expect(page.getByRole('dialog', {name: 'Task'})).toContainText('This task does not exist')
})
