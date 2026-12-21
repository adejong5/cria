import {describe, expect, it} from 'vitest'
import {buildTree, findNode, inside, type ListNode, placeAfterStep, placeAt, placeByDrop, positionBetween, rowsOf, stepsFrom, whereAll, withoutInbox} from '@/lists/tree'

function list(id: number, position: number, parent: number | null = null, title = `List ${id}`) {
	return {id, title, position, parent_project_id: parent}
}

function group(id: number, position: number) {
	return {...list(id, position, null, `Group ${id}`), is_group: true}
}

/**
 * 1 Planning
 * 2 Work, a group
 *   4 Clients
 *     6 Acme, inside a list: from before groups were told apart
 *   5 Admin
 * 3 Groceries
 */
const lists = [list(3, 300), list(1, 100), group(2, 200), list(5, 200, 2), list(4, 100, 2), list(6, 100, 4)]
const tree = buildTree(lists)

function shape(nodes: readonly ListNode[]): unknown {
	return nodes.map(node => node.children.length ? [node.list.id, shape(node.children)] : node.list.id)
}

/** The tree after a list has gone to a place, as the server would then send it. */
function moved(id: number, place: {parent: number | null, position: number} | null) {
	expect(place).not.toBeNull()
	return shape(buildTree(lists.map(each => each.id === id ? {...each, parent_project_id: place!.parent, position: place!.position} : each)))
}

describe('buildTree', () => {
	it('puts lists inside their groups, in the order of their positions', () => {
		expect(shape(tree)).toEqual([1, [2, [[4, [6]], 5]], 3])
	})

	it('orders equal positions by age, so that the order never jumps', () => {
		expect(shape(buildTree([list(9, 0), list(7, 0), list(8, 0)]))).toEqual([7, 8, 9])
	})

	it('puts a list at the top when its group isn\'t there for this person', () => {
		expect(shape(buildTree([list(1, 100), list(2, 50, 77)]))).toEqual([2, 1])
	})

	it('doesn\'t lose lists that are inside each other in a circle', () => {
		const built = buildTree([list(1, 100, 2), list(2, 100, 1), list(3, 100, 3)])
		const all = built.flatMap(node => [node.list.id, ...inside(node).map(each => each.id)]).sort()
		expect(all).toEqual([1, 2, 3])
	})

	it('leaves out what has no id, and what isn\'t a list of the person\'s own', () => {
		expect(buildTree([{title: 'Not saved yet'}])).toEqual([])
		expect(shape(buildTree([list(-2, 0), list(0, 0), list(1, 100)]))).toEqual([1])
	})
})

describe('withoutInbox', () => {
	it('leaves the Inbox out: it has its own place in the navigation', () => {
		expect(shape(withoutInbox(tree, 1))).toEqual([[2, [[4, [6]], 5]], 3])
		expect(shape(withoutInbox(tree, undefined))).toEqual(shape(tree))
	})

	it('keeps it when it is a group, or inside one', () => {
		expect(shape(withoutInbox(tree, 2))).toEqual(shape(tree))
		expect(shape(withoutInbox(tree, 5))).toEqual(shape(tree))
	})
})

describe('rowsOf', () => {
	it('lists every row with its depth', () => {
		expect(rowsOf(tree, new Set()).map(row => [row.node.list.id, row.depth])).toEqual([[1, 0], [2, 0], [4, 1], [6, 2], [5, 1], [3, 0]])
	})

	it('hides what is inside a folded group', () => {
		const rows = rowsOf(tree, new Set([2]))
		expect(rows.map(row => row.node.list.id)).toEqual([1, 2, 3])
		expect(rows.find(row => row.node.list.id === 2)?.folded).toBe(true)
	})

	it('doesn\'t call a list without lists inside folded', () => {
		expect(rowsOf(tree, new Set([1])).find(row => row.node.list.id === 1)?.folded).toBe(false)
	})

	it('folds a group that has no lists yet', () => {
		const rows = rowsOf(buildTree([group(1, 100)]), new Set([1]))
		expect(rows[0]?.folded).toBe(true)
	})
})

describe('inside', () => {
	it('names every list in a group, however deep', () => {
		expect(inside(findNode(tree, 2)!).map(each => each.id)).toEqual([4, 6, 5])
		expect(inside(findNode(tree, 3)!)).toEqual([])
	})
})

describe('positionBetween', () => {
	it('finds room between, before and after neighbours', () => {
		expect(positionBetween(100, 200)).toBe(150)
		expect(positionBetween(undefined, 200)).toBe(100)
		expect(positionBetween(200, undefined)).toBe(200 + 65536)
		expect(positionBetween(undefined, undefined)).toBe(65536)
	})
})

describe('placeAt', () => {
	it('moves a list among its neighbours', () => {
		expect(moved(3, placeAt(tree, 3, null, 0))).toEqual([3, 1, [2, [[4, [6]], 5]]])
		expect(moved(1, placeAt(tree, 1, null, 2))).toEqual([[2, [[4, [6]], 5]], 3, 1])
		expect(moved(1, placeAt(tree, 1, null, 99))).toEqual([[2, [[4, [6]], 5]], 3, 1])
	})

	it('moves a list into a group and out of one', () => {
		expect(moved(3, placeAt(tree, 3, 2, 1))).toEqual([1, [2, [[4, [6]], 3, 5]]])
		expect(moved(6, placeAt(tree, 6, null, 0))).toEqual([6, 1, [2, [4, 5]], 3])
	})

	it('puts lists into groups only, and a group into nothing', () => {
		expect(placeAt(tree, 1, 3, 0)).toBeNull()
		expect(placeAt(tree, 5, 4, 0)).toBeNull()
		expect(placeAt(buildTree([group(1, 100), group(2, 200)]), 2, 1, 0)).toBeNull()
	})

	it('leaves a list that is inside a list where it is, in another order', () => {
		const old = buildTree([list(1, 100), list(2, 100, 1), list(3, 200, 1)])
		expect(placeAt(old, 3, 1, 0)).toMatchObject({parent: 1, stays: true, position: 50})
	})

	it('refuses to put a group inside itself, or anywhere that isn\'t there', () => {
		expect(placeAt(tree, 2, 2, 0)).toBeNull()
		expect(placeAt(tree, 2, 6, 0)).toBeNull()
		expect(placeAt(tree, 2, 77, 0)).toBeNull()
		expect(placeAt(tree, 77, null, 0)).toBeNull()
	})
})

describe('placeAfterStep', () => {
	it('moves up and down among the neighbours, and stops at the ends', () => {
		expect(moved(2, placeAfterStep(tree, 2, 'up'))).toEqual([[2, [[4, [6]], 5]], 1, 3])
		expect(moved(2, placeAfterStep(tree, 2, 'down'))).toEqual([1, 3, [2, [[4, [6]], 5]]])
		expect(moved(5, placeAfterStep(tree, 5, 'up'))).toEqual([1, [2, [5, [4, [6]]]], 3])
		expect(placeAfterStep(tree, 1, 'up')).toBeNull()
		expect(placeAfterStep(tree, 3, 'down')).toBeNull()
		expect(placeAfterStep(tree, 6, 'down')).toBeNull()
	})

	it('moves into the group above, to its end', () => {
		expect(moved(3, placeAfterStep(tree, 3, 'into'))).toEqual([1, [2, [[4, [6]], 5, 3]]])
		expect(placeAfterStep(tree, 1, 'into')).toBeNull()
	})

	it('moves into no list, and moves no group into anything', () => {
		expect(placeAfterStep(tree, 2, 'into')).toBeNull()
		expect(placeAfterStep(tree, 5, 'into')).toBeNull()
		expect(placeAfterStep(buildTree([group(1, 100), group(2, 200)]), 2, 'into')).toBeNull()
	})

	it('moves out of a group, to just below it', () => {
		expect(moved(4, placeAfterStep(tree, 4, 'out'))).toEqual([1, [2, [5]], [4, [6]], 3])
		expect(moved(6, placeAfterStep(tree, 6, 'out'))).toEqual([1, [2, [4, 6, 5]], 3])
		expect(placeAfterStep(tree, 3, 'out')).toBeNull()
	})
})

describe('placeByDrop', () => {
	it('drops a list before or after another', () => {
		expect(moved(3, placeByDrop(tree, 3, 1, 'before'))).toEqual([3, 1, [2, [[4, [6]], 5]]])
		expect(moved(3, placeByDrop(tree, 3, 1, 'after'))).toEqual([1, 3, [2, [[4, [6]], 5]]])
		expect(moved(1, placeByDrop(tree, 1, 3, 'after'))).toEqual([[2, [[4, [6]], 5]], 3, 1])
		expect(moved(1, placeByDrop(tree, 1, 5, 'before'))).toEqual([[2, [[4, [6]], 1, 5]], 3])
	})

	it('drops a list into a group, to its end', () => {
		expect(moved(1, placeByDrop(tree, 1, 2, 'into'))).toEqual([[2, [[4, [6]], 5, 1]], 3])
		expect(placeByDrop(tree, 5, 3, 'into')).toBeNull()
	})

	it('refuses a drop on itself or inside itself', () => {
		expect(placeByDrop(tree, 2, 2, 'into')).toBeNull()
		expect(placeByDrop(tree, 2, 6, 'into')).toBeNull()
		expect(placeByDrop(tree, 2, 4, 'before')).toBeNull()
		expect(placeByDrop(tree, 2, 77, 'after')).toBeNull()
	})
})

describe('stepsFrom', () => {
	const all = whereAll(tree)

	function steps(id: number) {
		return stepsFrom(all.get(id)!, all).map(each => [each.step, each.into?.list.id ?? null])
	}

	it('names the steps a list can take, and the group each lands in', () => {
		expect(steps(1)).toEqual([['down', null]])
		expect(steps(2)).toEqual([['up', null], ['down', null]])
		expect(steps(3)).toEqual([['up', null], ['into', 2]])
		expect(steps(5)).toEqual([['up', 2], ['out', null]])
		expect(steps(6)).toEqual([['out', 2]])
	})

	it('names exactly the steps that lead somewhere', () => {
		for (const id of [1, 2, 3, 4, 5, 6]) {
			const possible = (['up', 'down', 'into', 'out'] as const).filter(step => placeAfterStep(tree, id, step) !== null)
			expect(steps(id).map(each => each[0]), `list ${id}`).toEqual(possible)
			for (const [step, into] of steps(id)) {
				expect(placeAfterStep(tree, id, step as 'up')!.parent, `list ${id} ${step}`).toBe(into)
			}
		}
	})
})

describe('a list whose group isn\'t among the lists', () => {
	// List 7's group, 99, is someone else's and not shared: 7 stands at the top.
	const shared = buildTree([group(1, 100), list(7, 200, 99), list(3, 300)])

	it('stays in its group when it is only put in another order', () => {
		expect(placeAfterStep(shared, 7, 'up')).toMatchObject({parent: null, stays: true})
		expect(placeAfterStep(shared, 7, 'down')).toMatchObject({parent: null, stays: true})
		expect(placeByDrop(shared, 7, 3, 'after')).toMatchObject({parent: null, stays: true})
	})

	it('leaves it when it is put into a group', () => {
		expect(placeAfterStep(shared, 7, 'into')).toMatchObject({parent: 1, stays: false})
		expect(placeByDrop(shared, 7, 1, 'into')).toMatchObject({parent: 1, stays: false})
	})

	it('says of every other move whether the group changes', () => {
		expect(placeAfterStep(tree, 5, 'up')).toMatchObject({parent: 2, stays: true})
		expect(placeAfterStep(tree, 5, 'out')).toMatchObject({parent: null, stays: false})
		expect(placeByDrop(tree, 6, 3, 'before')).toMatchObject({parent: null, stays: false})
	})
})
