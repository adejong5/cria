import {expect, test} from '@playwright/test'
import {newList, newPerson, newTask, saved, shownTasks, signIn} from './support'

test('a list is shown in the order asked for, and keeps it', async ({page, request}) => {
	const person = await newPerson(request)
	const list = await newList(person, 'Errands')
	for (const title of ['Pears', 'Apples', 'Milk']) {
		await newTask(person, list, title)
	}
	await signIn(page, person)
	await page.goto(`/lists/${list}`)
	await expect(page.getByRole('heading', {level: 1, name: 'Errands'})).toBeVisible()
	expect((await shownTasks(page)).toSorted()).toEqual(['Apples', 'Milk', 'Pears'])

	await page.getByLabel('Sort').selectOption({label: 'A to Z'})
	await expect.poll(() => shownTasks(page)).toEqual(['Apples', 'Milk', 'Pears'])

	// Chosen once: the list opens that way again.
	await page.reload()
	await expect(page.getByLabel('Sort')).toHaveValue('title')
	await expect.poll(() => shownTasks(page)).toEqual(['Apples', 'Milk', 'Pears'])
})

test('a task is moved up its list with the keyboard, and stays there', async ({page, request}) => {
	const person = await newPerson(request)
	const list = await newList(person, 'Packing')
	for (const title of ['Tent', 'Stove', 'Map']) {
		await newTask(person, list, title)
	}
	await signIn(page, person)
	await page.goto(`/lists/${list}`)
	const before = await shownTasks(page)
	const last = before[before.length - 1]!

	// One step at a time, as a person does: the handle keeps the keyboard between them.
	const handle = page.locator('li[data-task]', {hasText: last}).locator('[data-handle]')
	await handle.focus()
	await saved(page, '/position', () => page.keyboard.press('ArrowUp'))
	await expect.poll(() => shownTasks(page)).toEqual([before[0], last, before[1]])
	await expect(handle).toBeFocused()
	await saved(page, '/position', () => page.keyboard.press('ArrowUp'))
	const moved = [last, ...before.slice(0, -1)]
	await expect.poll(() => shownTasks(page)).toEqual(moved)

	await page.reload()
	await expect.poll(() => shownTasks(page)).toEqual(moved)
})
