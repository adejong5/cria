/** Orders things with a name by it, as a person reads a list of names; two alike keep one order. */
export function byTitle(a: {title?: string, id: number}, b: {title?: string, id: number}): number {
	return (a.title ?? '').localeCompare(b.title ?? '') || a.id - b.id
}
