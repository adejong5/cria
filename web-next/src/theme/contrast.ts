/** Relative luminance of a colour like #2F6B4F, as WCAG 2 defines it. */
export function luminance(hex: string): number {
	const match = /^#([0-9a-f]{6})$/i.exec(hex)
	if (!match?.[1]) {
		throw new Error(`not a #rrggbb colour: ${hex}`)
	}
	const value = parseInt(match[1], 16)
	const channel = (shift: number) => {
		const c = ((value >> shift) & 0xff) / 255
		return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
	}
	return 0.2126 * channel(16) + 0.7152 * channel(8) + 0.0722 * channel(0)
}

/** WCAG 2 contrast ratio of two colours, from 1 to 21. */
export function contrast(a: string, b: string): number {
	const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y) as [number, number]
	return (high + 0.05) / (low + 0.05)
}
