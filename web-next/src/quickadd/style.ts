import {PREFIXES, type PrefixMode} from '@upstream/modules/quickAddMagic/prefixes'
import type {Prefixes} from '@upstream/modules/quickAddMagic/types'

/** The two sets of shortcuts: upstream's own, and the ones Todoist uses. */
export type Style = 'vikunja' | 'todoist'

/** The signs a set of shortcuts writes a label, a list, a priority and a person with; none when it is off. */
export function prefixesOf(style: Style | 'off'): Prefixes | undefined {
	// Upstream names its sets the same.
	return style === 'off' ? undefined : PREFIXES[style as PrefixMode]
}

/**
 * Which shortcuts the person writes a task's details with, or 'off' for
 * none: then a line is a title. It is the classic app's setting, kept on
 * the account (`quick_add_magic_mode`): once one is chosen there, both
 * apps read a line the same way.
 *
 * Until then they differ. The classic app reads upstream's own signs;
 * Cria reads Todoist's, which the people it is made for come from. The
 * guide says so (docs/cria/guide/adding-tasks.md).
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
