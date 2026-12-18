// What Cria uses of upstream's quick-add parser (frontend/src/modules/
// quickAddMagic), said here so that upstream's files aren't held to this
// app's compiler settings. The build takes the real files (vite.config.ts);
// parse.test.ts holds them to what is said here.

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

declare module '@upstream/modules/quickAddMagic/prefixes' {
	export interface Prefixes {
		label: string
		project: string
		priority: string
		assignee: string
	}
	export enum PrefixMode {
		Disabled = 'disabled',
		Default = 'vikunja',
		Todoist = 'todoist',
	}
	export const PREFIXES: Record<PrefixMode, Prefixes | undefined>
}
