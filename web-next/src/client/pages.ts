/** One page of a list from the API. */
export interface Page<Item> {
	items?: Item[] | null
	total_pages?: number
}

/** More pages than this is a mistake somewhere, not a list. */
export const MOST_PAGES = 200

/** How many pages are asked for at a time. */
const TOGETHER = 6

/**
 * Everything of a list the API hands out in pages. The server decides how
 * long a page is (`service.maxitemsperpage`): the first page says how many
 * there are, and the rest are asked for a few at a time. A list of more
 * pages than can be is refused, not cut short: half of it would look whole.
 */
export async function everyPage<Item>(ask: (page: number) => Promise<Page<Item>>): Promise<Item[]> {
	const first = await ask(1)
	if (!first.items?.length) {
		return []
	}
	const last = first.total_pages ?? 1
	if (last > MOST_PAGES) {
		throw new Error(`The server has ${last} pages of this, more than can be shown.`)
	}
	const all = [first]
	for (let page = 2; page <= last; page += TOGETHER) {
		const some = Array.from({length: Math.min(TOGETHER, last - page + 1)}, (_, index) => ask(page + index))
		all.push(...await Promise.all(some))
	}
	return all.flatMap(page => page.items ?? [])
}
