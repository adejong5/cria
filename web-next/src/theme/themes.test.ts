import {describe, expect, it} from 'vitest'
import {contrast} from '@/theme/contrast'
import {type Palette, themes, variableOf} from '@/theme/themes'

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
	['danger', ['bg', 'surface']],
	['onDanger', ['danger']],
]

const seen: [Token, Token[]][] = [
	['borderStrong', ['bg', 'surface']],
	['primary', ['bg', 'surface']],
	['p1', ['bg', 'surface']],
	['p2', ['bg', 'surface']],
	['p3', ['bg', 'surface']],
	['p4', ['bg', 'surface']],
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
