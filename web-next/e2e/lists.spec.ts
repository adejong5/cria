import {expect, test} from '@playwright/test'
import {newList, newPerson, newTask, saved, shownTasks, signIn} from './support'

test('a list is shown in the order asked for, and keeps it', async ({page}) => {
	const person = await newPerson()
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

test('a task is moved up its list with the keyboard, and stays there', async ({page}) => {
	const person = await newPerson()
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

test('a group is made, holds lists and no tasks, and folds', async ({page}) => {
	const person = await newPerson()
	await signIn(page, person)
	await page.goto('/lists')
	// The Lists screen: on a wide window the sidebar has the lists too.
	const lists = page.getByRole('main')

	await lists.getByRole('button', {name: 'New group'}).click()
	const making = page.getByRole('dialog', {name: 'New group'})
	await making.getByLabel('Name').fill('Shops')
	await saved(page, '/cria/groups', () => making.getByRole('button', {name: 'Create'}).click())
	const group = lists.locator('li[data-list]', {has: page.locator('button[data-group]', {hasText: 'Shops'})})
	await expect(group).toBeVisible()
	// A group has no screen of its own.
	await expect(page).toHaveURL(/\/lists$/)
	await expect(group.getByRole('link')).toHaveCount(0)

	// A list is made in it, and opens.
	await group.getByRole('button', {name: 'More for Shops'}).click()
	await group.getByRole('menuitem', {name: 'New list in this group…'}).click()
	const adding = page.getByRole('dialog', {name: 'New list'})
	await adding.getByLabel('Name').fill('Corner shop')
	await saved(page, '/projects', () => adding.getByRole('button', {name: 'Create'}).click())
	await expect(page.getByRole('heading', {level: 1, name: 'Corner shop'})).toBeVisible()

	// The server keeps tasks out of the group itself.
	await page.goto('/lists')
	const groupId = Number(await group.getAttribute('data-list'))
	await expect(newTask(person, groupId, 'Milk')).rejects.toBeTruthy()

	// It is still a group after a reload, with its list under it, and folds.
	await page.reload()
	await expect(group).toBeVisible()
	const inside = lists.getByRole('link', {name: 'Corner shop'})
	await expect(inside).toBeVisible()
	await group.locator('button[data-group]').click()
	await expect(inside).toHaveCount(0)
})
