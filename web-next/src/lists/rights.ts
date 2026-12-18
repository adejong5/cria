/** What someone a list is shared with may do with it, as the server counts it. */
export type Right = 0 | 1 | 2

export const rights: readonly {value: Right, label: string, means: string}[] = [
	{value: 0, label: 'Can view', means: 'Sees the list and its tasks.'},
	{value: 1, label: 'Can edit', means: 'Adds, changes and completes tasks.'},
	{value: 2, label: 'Can manage', means: 'Also renames, shares, archives and deletes the list.'},
]

/** The right to give when nothing else is chosen: sharing a list is mostly for working on it together. */
export const DEFAULT_RIGHT: Right = 1

export function rightLabel(value: number | null | undefined): string {
	return rights.find(right => right.value === value)?.label ?? rights[0]!.label
}

export function toRight(value: unknown): Right {
	const number = Number(value)
	return number === 1 || number === 2 ? number : 0
}
