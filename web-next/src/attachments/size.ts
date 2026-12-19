// The server names its limit for an uploaded file as text ("20MB"), and
// counts it in whole megabytes of 1024 × 1024 bytes.

const MEGABYTE = 1024 * 1024

const UNITS: Record<string, number> = {
	'': 1, b: 1, k: 1024, kb: 1024, m: MEGABYTE, mb: MEGABYTE, g: 1024 * MEGABYTE, gb: 1024 * MEGABYTE, t: 1024 * 1024 * MEGABYTE, tb: 1024 * 1024 * MEGABYTE,
}

/**
 * The most bytes a file may have, from the server's own words for it;
 * null when they can't be read. As the server does: whole megabytes, and
 * its default of 20 where that comes to none.
 */
export function limitBytes(said: string | undefined | null): number | null {
	const [, amount, unit] = /^\s*(\d+(?:\.\d+)?)\s*([a-z]*)\s*$/i.exec(said ?? '') ?? []
	const each = UNITS[(unit ?? '').toLowerCase()]
	if (amount === undefined || each === undefined) {
		return null
	}
	const megabytes = Math.floor(Number(amount) * each / MEGABYTE)
	return (megabytes || 20) * MEGABYTE
}

/** A size for reading: 5 B, 340 KB, 1.2 MB, 20 MB. */
export function saySize(bytes: number): string {
	if (bytes < 1024) {
		return `${bytes} B`
	}
	const [amount, unit] = bytes < MEGABYTE ? [bytes / 1024, 'KB'] : bytes < 1024 * MEGABYTE ? [bytes / MEGABYTE, 'MB'] : [bytes / (1024 * MEGABYTE), 'GB']
	// One decimal below ten, none from there on, and never one that says nothing: 20 MB, not 20.0 MB.
	const rounded = amount < 10 ? Math.round(amount * 10) / 10 : Math.round(amount)
	return `${rounded} ${unit}`
}

/** Whether a file is shown as a picture: the server makes a small copy of those to show. */
export function isPicture(mime: string | undefined): boolean {
	return /^image\//i.test(mime ?? '')
}

/**
 * What is said of a file that is over the server's limit, whether it is
 * turned down here before it is sent or by the server after. `limit` is
 * null where the server's limit isn't known. A size that reads the same
 * as the limit is said as "a little over" it.
 */
export function sayTooLarge(name: string, size: number, limit: number | null): string {
	if (limit === null) {
		return `${name} is ${saySize(size)}, which is more than this server takes.`
	}
	const over = saySize(size) === saySize(limit) ? `a little over ${saySize(limit)}` : saySize(size)
	return `${name} is too large: ${over}. A file can be up to ${saySize(limit)}.`
}
