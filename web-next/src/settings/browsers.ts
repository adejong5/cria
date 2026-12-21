import {browserLabel} from '@/notifications/device'

/**
 * A name for a signed-in device, from what its program said it is when it
 * signed in: "Firefox on Linux" for a browser, and for anything else what
 * it said, cut short.
 */
export function browserName(said: string | undefined): string {
	const text = said?.trim() ?? ''
	if (text === '') {
		return 'A device'
	}
	const label = browserLabel(text)
	return label.startsWith('A browser') ? text.slice(0, 60) : label
}
