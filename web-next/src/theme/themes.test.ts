/// <reference types="node" />
import {readFileSync} from 'node:fs'
import {resolve} from 'node:path'
import {describe, expect, it} from 'vitest'
import {contrast} from '@/theme/contrast'
import {defaultTheme, type Palette, themeOf, themes, variableOf} from '@/theme/themes'

type Token = keyof Palette

// WCAG AA: 4.5 for text, 3 for what has to be seen to use a control.
const text: [Token, Token[]][] = [
	['text', ['bg', 'surface', 'surfaceAlt', 'primarySoft', 'accentSoft']],
	['muted', ['bg', 'surface', 'surfaceAlt']],
	['primaryText', ['bg', 'surface', 'surfaceAlt', 'primarySoft']],
	['onPrimary', ['primary']],
	['accentText', ['bg', 'surface', 'accentSoft']],
	['onAccent', ['accent']],
	['success', ['bg', 'surface']],
	['warning', ['bg', 'surface']],
	['danger', ['bg', 'surface', 'surfaceAlt']],
	['onDanger', ['danger']],
]

const seen: [Token, Token[]][] = [
	['borderStrong', ['bg', 'surface']],
	['primary', ['bg', 'surface']],
	['p1', ['bg', 'surface']],
	['p2', ['bg', 'surface']],
	['p3', ['bg', 'surface']],
	['p4', ['bg', 'surface']],
	// The tick of a checked task, on its priority's colour.
	['surface', ['p1', 'p2', 'p3', 'p4']],
]

describe.each(themes.flatMap(theme => (['light', 'dark'] as const).map(mode => ({name: `${theme.name}, ${mode}`, palette: theme[mode] as Palette}))))('$name', ({palette}) => {
	it.each(text.flatMap(([on, unders]) => unders.map(under => [on, under] as const)))('%s reads on %s', (on, under) => {
		expect(contrast(palette[on], palette[under])).toBeGreaterThanOrEqual(4.5)
	})

	it.each(seen.flatMap(([on, unders]) => unders.map(under => [on, under] as const)))('%s shows on %s', (on, under) => {
		expect(contrast(palette[on], palette[under])).toBeGreaterThanOrEqual(3)
	})
})

describe('themes', () => {
	it('have the same priority and status colours', () => {
		for (const mode of ['light', 'dark'] as const) {
			for (const token of ['p1', 'p2', 'p3', 'p4', 'success', 'warning', 'danger'] as const) {
				expect(new Set(themes.map(theme => theme[mode][token])).size, `${token}, ${mode}`).toBe(1)
			}
		}
	})

	it('have ids and names of their own', () => {
		expect(new Set(themes.map(theme => theme.id)).size).toBe(themes.length)
		expect(new Set(themes.map(theme => theme.name)).size).toBe(themes.length)
	})
})

describe('variableOf', () => {
	it('names the CSS variable of a token', () => {
		expect(variableOf('bg')).toBe('--cria-bg')
		expect(variableOf('surfaceAlt')).toBe('--cria-surface-alt')
		expect(variableOf('onPrimary')).toBe('--cria-on-primary')
		expect(variableOf('p1')).toBe('--cria-p1')
	})
})

describe('the docs', () => {
	// The docs site wears the default theme. Its stylesheet can't import
	// from here, so it repeats the values: this keeps the two the same.
	const styles = readFileSync(resolve(import.meta.dirname, '../../../docs/cria/.vitepress/theme/cria.css'), 'utf8')

	function tokens(block: string): Record<string, string> {
		return Object.fromEntries([...block.matchAll(/(--cria-[a-z0-9-]+):\s*(#[0-9A-Fa-f]{6});/g)].map(found => [found[1], found[2]!.toUpperCase()]))
	}
	const light = tokens(styles.slice(styles.indexOf(':root {'), styles.indexOf('.dark {')))
	const dark = tokens(styles.slice(styles.indexOf('.dark {'), styles.indexOf('/* Map the tokens')))
	const sage = themeOf(defaultTheme)

	it.each([['light', light, sage.light], ['dark', dark, sage.dark]] as const)('have the default theme\'s %s colours', (_mode, inDocs, palette) => {
		expect(Object.keys(inDocs).length).toBeGreaterThan(15)
		for (const [variable, colour] of Object.entries(inDocs)) {
			const token = (Object.keys(palette) as Token[]).find(candidate => variableOf(candidate) === variable)
			expect(token, `${variable} is no token of the app`).toBeDefined()
			expect(colour, variable).toBe(palette[token!].toUpperCase())
		}
	})
})
