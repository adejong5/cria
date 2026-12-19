import {beforeEach, describe, expect, it} from 'vitest'
import {FOLDED_KEY, resetFolded, useFolded} from '@/tasks/folded'
import {isBelow, nested, treeOf} from '@/tasks/nest'
import {rowsFrom} from '@/tasks/rows'
import type {Task} from '@/tasks/task'

/** A task, under the tasks named (as the server sends it: each parent in brief). */
function task(id: number, under: number[] = [], more: Partial<Task> = {}): Task {
	return {id, title: `Task ${id}`, ...(under.length ? {related_tasks: {parenttask: under.map(parent => ({id: parent, title: `Task ${parent}`, done: parent === 90}))}} : {}), ...more}
}

const rows = (...tasks: Task[]) => rowsFrom([{tasks, schedules: []}], 'UTC')
const drawn = (all: ReturnType<typeof nested>) => all.map(each => `${'  '.repeat(each.depth)}${each.row.task.id}${each.parent ? ` (of ${each.parent.id})` : ''}${each.folded ? ' +' + each.children : ''}`)

describe('subtasks in a list', () => {
	it('show under their parent, each level in the order the list has them', () => {
		expect(drawn(nested(rows(task(4, [2]), task(1), task(3, [1]), task(2), task(5, [3]), task(6, [1]))))).toEqual([
			'1',
			'  3',
			'    5',
			'  6',
			'2',
			'  4',
		])
	})

	it('show at the top, naming their parent, when that one isn\'t among the rows', () => {
		// 80 is in another list. Of several that aren't here, an open one is named before a finished one.
		expect(drawn(nested(rows(task(1, [80]), task(2, [90, 80]), task(3, [90]))))).toEqual(['1 (of 80)', '2 (of 80)', '3 (of 90)'])
		// Under the first parent that is here, and that one isn't named again.
		expect(drawn(nested(rows(task(1), task(2, [80, 1]))))).toEqual(['1', '  2'])
	})

	it('are folded away under a parent that is folded, and counted', () => {
		const all = rows(task(1), task(2, [1]), task(3, [2]), task(4, [1]), task(5))
		expect(drawn(nested(all, new Set([1])))).toEqual(['1 +2', '5'])
		expect(drawn(nested(all, new Set([2])))).toEqual(['1', '  2 +1', '  4', '5'])
		// A task with nothing under it here isn't folded, whatever was kept of it.
		expect(nested(all, new Set([5])).at(-1)).toMatchObject({folded: false, children: 0})
	})

	it('are all shown when tasks are each other\'s parents, which the server doesn\'t allow', () => {
		// The first of a ring goes to the top, the rest stay under it.
		expect(drawn(nested(rows(task(1, [2]), task(2, [1]), task(3, [3]))))).toEqual(['1 (of 2)', '  2', '3 (of 3)'])
		// A task under the ring stays under it, wherever it comes in the list.
		expect(drawn(nested(rows(task(3, [1]), task(1, [2]), task(2, [1]))))).toEqual(['1 (of 2)', '  3', '  2'])
		expect(drawn(nested(rows(task(1, [2]), task(2, [3]), task(3, [1]), task(4, [3]))))).toEqual(['1 (of 2)', '  3', '    2', '    4'])
	})

	it('know what is under what, at any depth', () => {
		const tree = treeOf(rows(task(1), task(2, [1]), task(3, [2]), task(4)))
		expect(isBelow(tree, 3, 1)).toBe(true)
		expect(isBelow(tree, 2, 1)).toBe(true)
		expect(isBelow(tree, 1, 3)).toBe(false)
		expect(isBelow(tree, 4, 1)).toBe(false)
		expect(isBelow(tree, 1, 1)).toBe(false)
	})
})

describe('what is folded', () => {
	beforeEach(() => {
		localStorage.clear()
		resetFolded()
	})

	it('is kept in this browser, and let go when it is unfolded', () => {
		const {folded, set} = useFolded()
		set(3, true)
		set(7, true)
		// Folded already: nothing is changed, and nothing written.
		const before = folded.value
		set(3, true)
		expect(folded.value).toBe(before)
		expect([...folded.value]).toEqual([3, 7])
		expect(localStorage.getItem(FOLDED_KEY)).toBe('[3,7]')
		resetFolded()
		expect([...folded.value]).toEqual([3, 7])
		set(7, false)
		set(3, false)
		expect(localStorage.getItem(FOLDED_KEY)).toBeNull()
	})

	it('is nothing when what was kept can\'t be read', () => {
		localStorage.setItem(FOLDED_KEY, '{"not": "a list"')
		resetFolded()
		expect(useFolded().folded.value.size).toBe(0)
		localStorage.setItem(FOLDED_KEY, '[1, "two", 3.5, 4]')
		resetFolded()
		expect([...useFolded().folded.value]).toEqual([1, 4])
	})
})
