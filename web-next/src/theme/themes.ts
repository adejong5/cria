/**
 * Cria's colour themes. Each has a light and a dark palette of the same
 * tokens, which reach the page as CSS variables (--cria-bg and so on).
 *
 * Colours have jobs. `primary` is for buttons, links and the thing to do
 * next. `accent` is for wins (a finished task, an empty Today) and never
 * means "warning". Priorities and the status colours are the same in every
 * theme.
 *
 * themes.test.ts holds every palette to WCAG AA.
 */
export interface Palette {
	/** The page behind everything. */
	bg: string
	/** Cards, panels, fields. */
	surface: string
	/** The sidebar, and rows under the pointer. */
	surfaceAlt: string
	border: string
	/** A border that has to be seen to use the control: fields, checkboxes. */
	borderStrong: string
	text: string
	/** Secondary text. */
	muted: string
	/** Filled buttons and marks. */
	primary: string
	/** Text and icons in the main colour, on bg, surface or primarySoft. */
	primaryText: string
	/** Text on `primary`. */
	onPrimary: string
	/** A quiet wash of the main colour: the selected item. */
	primarySoft: string
	/** Fills in the accent colour, with `onAccent` on them. */
	accent: string
	/** Text and icons in the accent colour. */
	accentText: string
	onAccent: string
	accentSoft: string
	success: string
	warning: string
	danger: string
	/** Text on a filled `danger` button. */
	onDanger: string
	/** Laid over the page behind a dialog, see-through. */
	scrim: string
	p1: string
	p2: string
	p3: string
	p4: string
}

export type Mode = 'light' | 'dark'

export interface Theme {
	id: string
	name: string
	/** What the colours are, in a few words. */
	colours: string
	light: Palette
	dark: Palette
}

// The same in every theme.
const fixedLight = {
	success: '#2F7A4A',
	warning: '#9A5B0B',
	danger: '#B23A32',
	onDanger: '#FFFFFF',
	scrim: '#1B1F1D',
	p1: '#C2453C',
	p2: '#B8690F',
	p3: '#3C78B5',
	p4: '#7C807E',
}

const fixedDark = {
	success: '#7CCB93',
	warning: '#E7B266',
	danger: '#F08A80',
	onDanger: '#2A0E0B',
	scrim: '#000000',
	p1: '#F07A70',
	p2: '#E9A15A',
	p3: '#7FB0E3',
	p4: '#8C928E',
}

export const themes = [
	{
		id: 'sage-gold',
		name: 'Sage & Vicuña Gold',
		colours: 'Sage green with a gold accent',
		light: {
			bg: '#F7F5F0', surface: '#FFFFFF', surfaceAlt: '#EEEBE3', border: '#E2DED4', borderStrong: '#8A8D86',
			text: '#23272A', muted: '#5C6064',
			primary: '#2F6B4F', primaryText: '#2A6149', onPrimary: '#FFFFFF', primarySoft: '#E3EFE7',
			accent: '#E0A24A', accentText: '#7D4F15', onAccent: '#2B1B05', accentSoft: '#F6EBDD',
			...fixedLight,
		},
		dark: {
			bg: '#151816', surface: '#1E2220', surfaceAlt: '#191C1A', border: '#2E3330', borderStrong: '#727A74',
			text: '#ECEDE9', muted: '#A3A9A4',
			primary: '#7CC3A0', primaryText: '#8DCFAE', onPrimary: '#10241A', primarySoft: '#233A2E',
			accent: '#E0A964', accentText: '#E6B676', onAccent: '#2B1B05', accentSoft: '#3A2E1F',
			...fixedDark,
		},
	},
	{
		id: 'sage-oat',
		name: 'Sage & Oat',
		colours: 'Sage green with a clay accent',
		light: {
			bg: '#F6F3EC', surface: '#FFFEFB', surfaceAlt: '#ECE7DB', border: '#DFD9CB', borderStrong: '#8C897E',
			text: '#26282A', muted: '#5E6059',
			primary: '#3B6B55', primaryText: '#34604C', onPrimary: '#FFFFFF', primarySoft: '#E2EDE5',
			accent: '#D08E72', accentText: '#8A4A30', onAccent: '#2E140A', accentSoft: '#F5E6DE',
			...fixedLight,
		},
		dark: {
			bg: '#171815', surface: '#20211D', surfaceAlt: '#1B1C19', border: '#32342E', borderStrong: '#797B70',
			text: '#EDECE6', muted: '#A7A99F',
			primary: '#86C2A4', primaryText: '#94CDB0', onPrimary: '#10241A', primarySoft: '#25392F',
			accent: '#DBA088', accentText: '#E3AE98', onAccent: '#2E140A', accentSoft: '#3B2A22',
			...fixedDark,
		},
	},
	{
		id: 'andes-lake',
		name: 'Andes Lake',
		colours: 'Teal with a coral accent',
		light: {
			bg: '#F2F6F6', surface: '#FFFFFF', surfaceAlt: '#E4ECEC', border: '#D5DFDF', borderStrong: '#7F8B8B',
			text: '#1F282A', muted: '#566265',
			primary: '#1F6F78', primaryText: '#1B656D', onPrimary: '#FFFFFF', primarySoft: '#DDEEF0',
			accent: '#EE8E7A', accentText: '#A03F2B', onAccent: '#33100A', accentSoft: '#FBE7E2',
			...fixedLight,
		},
		dark: {
			bg: '#12181A', surface: '#1A2224', surfaceAlt: '#161D1F', border: '#2A3538', borderStrong: '#6C7C80',
			text: '#E8EEEE', muted: '#9FACAE',
			primary: '#6FC3CC', primaryText: '#83CFD7', onPrimary: '#082326', primarySoft: '#1D383C',
			accent: '#F09A88', accentText: '#F3A999', onAccent: '#33100A', accentSoft: '#40261F',
			...fixedDark,
		},
	},
	{
		id: 'heather',
		name: 'Heather',
		colours: 'Violet with a rose accent',
		light: {
			bg: '#F7F5F9', surface: '#FFFFFF', surfaceAlt: '#ECE8F1', border: '#DFDAE6', borderStrong: '#8A8494',
			text: '#27242C', muted: '#605B69',
			primary: '#6B4FA0', primaryText: '#644996', onPrimary: '#FFFFFF', primarySoft: '#EBE5F6',
			accent: '#E58FAA', accentText: '#9C3558', onAccent: '#350D1B', accentSoft: '#FAE6EC',
			...fixedLight,
		},
		dark: {
			bg: '#17151B', surface: '#201D26', surfaceAlt: '#1B1920', border: '#332F3B', borderStrong: '#7B7488',
			text: '#EDEAF1', muted: '#A9A3B3',
			primary: '#B49CE0', primaryText: '#C0ABE8', onPrimary: '#1E1236', primarySoft: '#30284A',
			accent: '#E99AB3', accentText: '#EDA9BF', onAccent: '#350D1B', accentSoft: '#40222D',
			...fixedDark,
		},
	},
] as const satisfies readonly Theme[]

export type ThemeId = typeof themes[number]['id']

export const defaultTheme: ThemeId = 'sage-gold'

export function isThemeId(value: unknown): value is ThemeId {
	return themes.some(theme => theme.id === value)
}

export function themeOf(id: ThemeId): Theme {
	return themes.find(theme => theme.id === id) ?? themes[0]
}

/** The CSS variable of a token: surfaceAlt is --cria-surface-alt. */
export function variableOf(token: keyof Palette): string {
	return '--cria-' + token.replace(/[A-Z]/g, letter => '-' + letter.toLowerCase())
}
