/// <reference types="node" />
import {readFileSync} from 'node:fs'
import {resolve} from 'node:path'
import {beforeEach, describe, expect, it} from 'vitest'
import {defaultTheme, themeOf} from '@/theme/themes'
import {applyPalette, parseChoice, STORAGE_KEY, startTheme, useTheme} from '@/theme/useTheme'

describe('parseChoice', () => {
	it('is the default theme, by the device, when nothing is stored', () => {
		expect(parseChoice(null)).toEqual({theme: 'sage-gold', mode: 'system'})
	})

	it('reads a stored choice', () => {
		expect(parseChoice('{"theme":"heather","mode":"dark"}')).toEqual({theme: 'heather', mode: 'dark'})
	})

	it('keeps what it knows of a choice and drops the rest', () => {
		expect(parseChoice('{"theme":"neon","mode":"dark"}')).toEqual({theme: 'sage-gold', mode: 'dark'})
		expect(parseChoice('{"theme":"heather","mode":"dim"}')).toEqual({theme: 'heather', mode: 'system'})
		expect(parseChoice('not json')).toEqual({theme: 'sage-gold', mode: 'system'})
		expect(parseChoice('null')).toEqual({theme: 'sage-gold', mode: 'system'})
		expect(parseChoice('"heather"')).toEqual({theme: 'sage-gold', mode: 'system'})
	})
})

describe('applyPalette', () => {
	it('puts every token on the root as a CSS variable', () => {
		const root = document.createElement('div')
		applyPalette(themeOf('heather').dark, 'dark', root)
		expect(root.style.getPropertyValue('--cria-primary')).toBe(themeOf('heather').dark.primary)
		expect(root.style.getPropertyValue('--cria-surface-alt')).toBe(themeOf('heather').dark.surfaceAlt)
		expect(root.style.getPropertyValue('--cria-p1')).toBe(themeOf('heather').dark.p1)
		expect(root.dataset.mode).toBe('dark')
	})
})

describe('useTheme', () => {
	beforeEach(() => {
		localStorage.clear()
		startTheme()
	})

	it('shows a choice at once and keeps it on this device', () => {
		const {choose, choice, mode} = useTheme()
		choose({theme: 'andes-lake', mode: 'dark'})

		expect(choice.value).toEqual({theme: 'andes-lake', mode: 'dark'})
		expect(mode.value).toBe('dark')
		expect(document.documentElement.style.getPropertyValue('--cria-primary')).toBe(themeOf('andes-lake').dark.primary)
		expect(parseChoice(localStorage.getItem(STORAGE_KEY))).toEqual({theme: 'andes-lake', mode: 'dark'})
	})

	it('changes the mode alone', () => {
		const {choose, choice} = useTheme()
		choose({theme: 'heather', mode: 'dark'})
		choose({mode: 'light'})

		expect(choice.value).toEqual({theme: 'heather', mode: 'light'})
		expect(document.documentElement.style.getPropertyValue('--cria-bg')).toBe(themeOf('heather').light.bg)
	})

	it('takes the choice made in another tab', () => {
		const {choice} = useTheme()
		window.dispatchEvent(new StorageEvent('storage', {key: STORAGE_KEY, newValue: '{"theme":"sage-oat","mode":"light"}'}))

		expect(choice.value).toEqual({theme: 'sage-oat', mode: 'light'})
		expect(document.documentElement.style.getPropertyValue('--cria-accent')).toBe(themeOf('sage-oat').light.accent)
	})
})

describe('the first paint', () => {
	// index.html decides light or dark before any of this is loaded, from
	// the same stored choice. It can't import the key: this holds it to it.
	const page = readFileSync(resolve(import.meta.dirname, '../../index.html'), 'utf8')

	it('reads the choice from where it is kept, in the shape it is kept in', () => {
		expect(page).toContain(`localStorage.getItem('${STORAGE_KEY}')`)
		const stored = JSON.stringify({theme: 'heather', mode: 'dark'})
		expect(parseChoice(stored).mode).toBe('dark')
		expect(page).toContain("|| '{}').mode")
	})

	it('has the same colour for the browser\'s bars in the page and in the installed app', () => {
		// Until the script runs, an installed app shows the manifest's colour.
		const manifest = JSON.parse(readFileSync(resolve(import.meta.dirname, '../../public/manifest.webmanifest'), 'utf8')) as {theme_color: string, background_color: string}
		const light = themeOf(defaultTheme).light.bg
		expect(page).toContain(`<meta name="theme-color" content="${light}">`)
		expect(manifest.theme_color).toBe(light)
		expect(manifest.background_color).toBe(light)
	})
})
