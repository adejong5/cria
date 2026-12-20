/**
 * The colours a list can have. They are the person's data, kept with the
 * list on the server as six hex digits, and the same in every theme: each
 * is strong enough to tell apart as a dot on a light and on a dark page.
 */
export const listColours = [
	{hex: '4E9A6F', name: 'Green'},
	{hex: '2E9C9C', name: 'Teal'},
	{hex: '4A86C5', name: 'Blue'},
	{hex: '8A6BBE', name: 'Purple'},
	{hex: 'C5609A', name: 'Pink'},
	{hex: 'D2574E', name: 'Red'},
	{hex: 'D98A3A', name: 'Orange'},
	{hex: 'C9A227', name: 'Yellow'},
	{hex: '8A8F8C', name: 'Grey'},
] as const

/** A list's colour as CSS, or nothing when it has none or it isn't a colour. */
export function cssColour(hex: string | undefined): string | undefined {
	const digits = (hex ?? '').replace(/^#/, '')
	return /^[0-9a-fA-F]{6}$/.test(digits) ? '#' + digits : undefined
}

/** A colour as it is kept here: its digits, in capitals; empty for none. */
export function digitsOf(hex: string | undefined): string {
	return (hex ?? '').replace(/^#/, '').toUpperCase()
}

/** What a colour is called, for a screen reader; any other colour is "its own". */
export function colourName(hex: string | undefined): string {
	const digits = digitsOf(hex)
	return listColours.find(colour => colour.hex === digits)?.name ?? (cssColour(hex) ? 'A colour of its own' : 'No colour')
}
