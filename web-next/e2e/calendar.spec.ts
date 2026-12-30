import {expect, test} from '@playwright/test'
import {criaDepartmentsCreate, criaTaskScheduleRead, projectUsersCreate, taskAssigneesCreate, tasksRead, userShow} from '../src/client/generated'
import {days, inboxOf, isPhone, newList, newPerson, newTask, saved, signIn} from './support'

test('a task without a date is planned from the tray, for as long as was said, and dragged to another time', async ({page}) => {
	const {tomorrow} = days()
	const person = await newPerson()
	const inbox = await inboxOf(person)
	const task = await newTask(person, inbox, 'Fix the gate')
	await newTask(person, inbox, 'Has a day', tomorrow)
	// What is to buy in a store isn't planned.
	const shop = await newList(person, 'Shop')
	await criaDepartmentsCreate({client: person.client, path: {project: shop}, body: {title: 'Dairy'}})
	await newTask(person, shop, 'Milk')
	// Nor is what someone else is to do in a list they share.
	const other = await newPerson()
	const shared = await newList(person, 'Shared')
	await projectUsersCreate({client: person.client, path: {project: shared}, body: {username: other.username, permission: 1}})
	const theirs = await newTask(person, shared, 'Theirs')
	await taskAssigneesCreate({client: person.client, path: {task: theirs}, body: {user_id: (await userShow({client: other.client})).data.id!}})
	await signIn(page, person)
	const asked = page.waitForResponse(answer => answer.url().includes('/api/v2/tasks?') && answer.url().includes('filter_include_nulls=true'))
	await page.goto(`/calendar?day=${tomorrow}`)
	// All of that is the server's doing: its pages have only what the tray shows.
	expect((await (await asked).json() as {items: {title: string}[]}).items.map(each => each.title)).toEqual(['Fix the gate'])

	const tray = page.locator('[data-tray]')
	const row = tray.locator('li[data-task]', {hasText: 'Fix the gate'})
	await expect(row).toBeVisible()
	await expect(tray.locator('li[data-task]')).toHaveCount(1)

	const dialog = page.getByRole('dialog', {name: 'Plan this task'})
	if (isPhone(page)) {
		// The tray is below the day there: the button says when.
		await row.getByRole('button', {name: 'Plan Fix the gate'}).click()
		await expect(dialog.getByLabel('Starts')).toHaveValue('09:00')
		await dialog.getByLabel('Starts').fill('10:00')
	} else {
		// Onto ten o'clock, which is in sight: the hours start at seven.
		const column = page.locator(`section[data-day="${tomorrow}"]`)
		const box = (await column.boundingBox())!
		await row.dragTo(column, {targetPosition: {x: box.width / 2, y: box.height * 10 / 24 + 2}})
		await expect(dialog.getByLabel('Starts')).toHaveValue('10:00')
	}
	await expect(dialog.getByLabel('Day')).toHaveValue(tomorrow)
	await expect(dialog.getByLabel('Ends')).toHaveValue('10:30')
	await dialog.getByLabel('Duration').selectOption('60')
	await expect(dialog.getByLabel('Ends')).toHaveValue('11:00')
	await saved(page, `/tasks/${task}`, () => dialog.getByRole('button', {name: 'Save'}).click())

	await expect(dialog).toHaveCount(0)
	await expect(row).toHaveCount(0)
	await expect(page.locator(`section[data-day="${tomorrow}"] li[data-entry="task:${task}"]`)).toBeVisible()
	await expect(page.getByText('Planned: Tomorrow, 10:00 AM to 11:00 AM')).toBeVisible()

	if (!isPhone(page)) {
		// Dragged on, by its middle: two hours later, as long as before.
		const entry = page.locator(`li[data-entry="task:${task}"]`)
		const column = page.locator(`section[data-day="${tomorrow}"]`)
		const box = (await column.boundingBox())!
		await saved(page, `/tasks/${task}`, () => entry.dragTo(column, {targetPosition: {x: box.width / 2, y: box.height * 12.5 / 24 + 2}}))
		await expect(page.getByText('Moved: Tomorrow, 12:00 PM to 1:00 PM')).toBeVisible()
	}
	const at = isPhone(page) ? ['10', '11'] : ['12', '13']

	// As the server has it: a time and an end, which its calendar event is made from.
	await expect.poll(async () => {
		const {due_date: due, end_date: end} = (await tasksRead({client: person.client, path: {task}})).data
		return [due, end]
	}).toEqual(at.map(hour => `${tomorrow}T${hour}:00:00Z`))
	expect((await criaTaskScheduleRead({client: person.client, path: {task}})).data).toMatchObject({has_time: true, timezone: 'UTC'})
})
