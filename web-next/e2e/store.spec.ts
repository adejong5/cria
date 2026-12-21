import {expect, type Page, test} from '@playwright/test'
import {criaDepartmentsCreate, criaTaskDepartmentUpdate} from '../src/client/generated'
import {newList, newPerson, newTask, type Person, saved, signIn} from './support'

/** What the store view shows: each department with its items, as they are walked. */
async function aisles(page: Page): Promise<[string, string[]][]> {
	return page.locator('[data-department]').evaluateAll(groups => groups.map(group => [
		// The heading ends in the number of items: left out.
		group.querySelector('h2')?.firstChild?.textContent?.trim() ?? '',
		[...group.querySelectorAll('li[data-task] a')].map(link => link.textContent?.trim() ?? ''),
	] as [string, string[]]))
}

async function newDepartment(person: Person, list: number, title: string): Promise<number> {
	return (await criaDepartmentsCreate({client: person.client, path: {project: list}, body: {title}})).data.id!
}

test('a grocery list is shown in the order the store is walked', async ({page}) => {
	const person = await newPerson()
	const list = await newList(person, 'Groceries')
	// The store's departments, from the door to the till.
	const produce = await newDepartment(person, list, 'Produce')
	await newDepartment(person, list, 'Bakery')
	const dairy = await newDepartment(person, list, 'Dairy')
	const apples = await newTask(person, list, 'Apples')
	const yoghurt = await newTask(person, list, 'Yoghurt')
	await newTask(person, list, 'Milk')
	await newTask(person, list, 'Bread')
	await criaTaskDepartmentUpdate({client: person.client, path: {task: apples}, body: {department_id: produce}})
	await criaTaskDepartmentUpdate({client: person.client, path: {task: yoghurt}, body: {department_id: dairy}})

	await signIn(page, person)
	await page.goto(`/lists/${list}`)
	await expect(page.getByRole('heading', {level: 1, name: 'Groceries'})).toBeVisible()
	await page.getByLabel('Sort').selectOption({label: 'Department'})
	await expect(page.locator('[data-department]').first()).toBeVisible()

	// Put where they are in the store: milk through the task itself, bread from the list.
	await page.getByRole('link', {name: 'Milk'}).click()
	const panel = page.getByRole('dialog', {name: 'Task'})
	await saved(page, '/department', async () => {
		await panel.locator('select[data-field="department"]').selectOption({label: 'Dairy'})
	})
	await panel.getByRole('button', {name: 'Close the task'}).click()
	// The row's own choice has every department in it once it is being used.
	const ofBread = page.getByLabel('Department of Bread')
	await ofBread.focus()
	await saved(page, '/department', async () => {
		await ofBread.selectOption({label: 'Bakery'})
	})

	const walked: [string, string[]][] = [['Produce', ['Apples']], ['Bakery', ['Bread']], ['Dairy', ['Milk', 'Yoghurt']]]
	await expect.poll(() => aisles(page)).toEqual(walked)

	// As the server has it, and so on every device.
	await page.reload()
	await expect.poll(() => aisles(page)).toEqual(walked)
})
