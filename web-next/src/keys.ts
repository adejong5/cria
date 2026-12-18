/**
 * Whether a key was pressed to an input method that is putting text
 * together (Chinese, Japanese, Korean): its Enter takes the text that is
 * offered and its Escape drops it. Neither is meant for the app.
 */
export function composing(event: KeyboardEvent): boolean {
	// 229 is what some browsers report for such a key before they say it is composing.
	return event.isComposing || event.keyCode === 229
}
