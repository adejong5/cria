/**
 * An address the server names for the browser to go to, at another site:
 * taken only when it is a web address, never a script or anything else.
 */
export function webAddress(value: unknown): string {
	if (typeof value !== 'string' || value === '') {
		return ''
	}
	try {
		return ['https:', 'http:'].includes(new URL(value).protocol) ? value : ''
	} catch {
		return ''
	}
}
