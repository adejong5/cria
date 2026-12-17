/** One page of a list from the API. */
export interface Page<Item> {
	items?: Item[] | null
	total_pages?: number
}

/** More pages than this is a mistake somewhere, not a list. */
const MOST_PAGES = 200

/**
 * Everything of a list the API hands out in pages. The server decides how
 * long a page is (`service.maxitemsperpage`): the first page says how many
 * there are, and the rest are asked for together.
 */
export async function everyPage<Item>(ask: (page: number) => Promise<Page<Item>>): Promise<Item[]> {
	const first = await ask(1)
	if (!first.items?.length) {
		return []
	}
	const last = Math.min(first.total_pages ?? 1, MOST_PAGES)
	const rest = await Promise.all(Array.from({length: Math.max(0, last - 1)}, (_, index) => ask(index + 2)))
	return [first, ...rest].flatMap(page => page.items ?? [])
}
