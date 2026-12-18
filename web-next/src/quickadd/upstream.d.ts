// What Cria uses of upstream's quick-add parser (frontend/src/modules/
// quickAddMagic), said here so that upstream's files aren't held to this
// app's compiler settings. The build takes the real files (vite.config.ts).
// Nothing checks these lines against them: when upstream changes what a
// function takes or gives, it is read.test.ts, which runs the real files,
// that fails.

declare module '@upstream/modules/quickAddMagic/dateParser' {
	export function parseDate(text: string, now?: Date): {newText: string, date: Date | null}
}

declare module '@upstream/modules/quickAddMagic/prefixParser' {
	export function getItemsFromPrefix(text: string, prefix: string): string[]
}

declare module '@upstream/modules/quickAddMagic/priorityParser' {
	export function getPriority(text: string, prefix: string): number | null
}

declare module '@upstream/modules/quickAddMagic/textCleanup' {
	export function cleanupItemText(text: string, items: string[], prefix: string): string
}

declare module '@upstream/modules/quickAddMagic/types' {
	export interface Prefixes {
		label: string
		project: string
		priority: string
		assignee: string
	}
}

declare module '@upstream/modules/quickAddMagic/prefixes' {
	import type {Prefixes} from '@upstream/modules/quickAddMagic/types'
	export enum PrefixMode {
		Disabled = 'disabled',
		Default = 'vikunja',
		Todoist = 'todoist',
	}
	export const PREFIXES: Record<PrefixMode, Prefixes | undefined>
}
