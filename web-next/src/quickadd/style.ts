import type {Style} from '@/quickadd/read'

/**
 * Which shortcuts the person writes a task's details with, or 'off' for
 * none: then a line is a title. It is the classic app's setting, kept on
 * the account (`quick_add_magic_mode`), so that both apps read a line the
 * same way. Until one is chosen it is Todoist's.
 */
export function styleOf(frontendSettings: unknown): Style | 'off' {
	const chosen = typeof frontendSettings === 'object' && frontendSettings !== null
		? (frontendSettings as {quick_add_magic_mode?: unknown}).quick_add_magic_mode
		: undefined
	if (chosen === 'disabled') {
		return 'off'
	}
	return chosen === 'vikunja' ? 'vikunja' : 'todoist'
}
