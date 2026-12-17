/** One page of a list from the API. */
export interface Page<Item> {
	items?: Item[] | null
	total_pages?: number
}

/** More pages than this is a mistake somewhere, not a list. */
const MOST_PAGES = 200

/**
 * Everything of a list the API hands out in pages. The server decides how
 * long a page is (`service.maxitemsperpage`), so the pages are asked for
 * one after another until it says there are no more.
 */
export async function everyPage<Item>(ask: (page: number) => Promise<Page<Item>>): Promise<Item[]> {
	const all: Item[] = []
	for (let page = 1; page <= MOST_PAGES; page++) {
		const got = await ask(page)
		all.push(...got.items ?? [])
		if (page >= (got.total_pages ?? 1) || !got.items?.length) {
			break
		}
	}
	return all
}
