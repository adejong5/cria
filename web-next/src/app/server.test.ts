import {describe, expect, it} from 'vitest'
import {cameOverHttps, checkServer, onThisDevice, readAddress, withinReach} from '@/app/server'

describe('an address as someone types it', () => {
	it('is https unless it says otherwise', () => {
		expect(readAddress('cria.example.com')).toBe('https://cria.example.com')
		expect(readAddress('  cria.example.com/  ')).toBe('https://cria.example.com')
		expect(readAddress('https://cria.example.com/')).toBe('https://cria.example.com')
		expect(readAddress('HTTPS://Cria.Example.com')).toBe('https://cria.example.com')
		expect(readAddress('http://192.168.1.5:3456')).toBe('http://192.168.1.5:3456')
	})

	it('keeps a path the server is under, and drops what comes after', () => {
		expect(readAddress('example.com/cria/')).toBe('https://example.com/cria')
		expect(readAddress('https://example.com/cria?x=1#y')).toBe('https://example.com/cria')
	})

	it('is none when it is no web address', () => {
		for (const typed of ['', '   ', 'two words', 'ftp://example.com', 'vikunja-cria://x', 'javascript:alert(1)', 'https://', 'https://someone:secret@example.com']) {
			expect(readAddress(typed), typed).toBeNull()
		}
	})
})

describe('what a page can reach', () => {
	const app = new URL('https://localhost/server')
	const browser = new URL('http://127.0.0.1:3479/server')

	it('is https only, from the app\'s own pages', () => {
		expect(withinReach('https://cria.example.com', app)).toBe(true)
		expect(withinReach('http://cria.example.com', app)).toBe(false)
		expect(withinReach('http://192.168.1.5:3456', app)).toBe(false)
		expect(withinReach('http://localhost.example.com', app)).toBe(false)
	})

	it('includes the device itself over plain http', () => {
		expect(withinReach('http://localhost:3456', app)).toBe(true)
		expect(withinReach('http://127.0.0.1:3456', app)).toBe(true)
	})

	it('knows a page that came over https, as the app\'s own do', () => {
		expect(cameOverHttps(new URL('https://localhost/server'))).toBe(true)
		expect(cameOverHttps(new URL('http://localhost:4173/server'))).toBe(false)
	})

	it('knows plain http on the device itself, which only a debug build of the app may use', () => {
		expect(onThisDevice('http://localhost:3456')).toBe(true)
		expect(onThisDevice('http://127.0.0.1:3456')).toBe(true)
		expect(onThisDevice('https://localhost')).toBe(false)
		expect(onThisDevice('http://192.168.1.5:3456')).toBe(false)
		expect(onThisDevice('https://cria.example.com')).toBe(false)
	})

	it('is anything, from a page that came over plain http itself', () => {
		expect(withinReach('http://192.168.1.5:3456', browser)).toBe(true)
		expect(withinReach('https://cria.example.com', browser)).toBe(true)
	})
})

describe('asking a server who it is', () => {
	const answering = (status: number | null, about: {version?: boolean, refusal?: boolean} = {}) =>
		() => Promise.resolve(status === null ? null : {status, version: about.version ?? false, refusal: about.refusal ?? false})

	it('is Cria when its own route refuses in the server\'s words, or tells its version', async () => {
		expect(await checkServer('https://cria.example.com', answering(401, {refusal: true}))).toBe('cria')
		expect(await checkServer('https://cria.example.com', answering(200, {version: true}))).toBe('cria')
	})

	it('is something else when there is no such route', async () => {
		expect(await checkServer('https://example.com', answering(404))).toBe('other')
		expect(await checkServer('https://example.com', answering(404, {refusal: true}))).toBe('other')
		expect(await checkServer('https://example.com', answering(403))).toBe('other')
		expect(await checkServer('https://example.com', answering(502))).toBe('other')
		// A site that answers every address with a page of its own.
		expect(await checkServer('https://example.com', answering(200))).toBe('other')
	})

	it('is something else when a gate in front of the site refuses, not the server', async () => {
		// Basic auth, or a login page in front of everything: a 401 at every address.
		expect(await checkServer('https://gated.example.com', answering(401))).toBe('other')
	})

	it('is unreachable when nothing answers', async () => {
		expect(await checkServer('https://nowhere.example.com', answering(null))).toBe('unreachable')
	})

	it('asks the address it was given', async () => {
		const asked: string[] = []
		await checkServer('https://cria.example.com/under', address => {
			asked.push(address)
			return Promise.resolve({status: 401, version: false, refusal: true})
		})
		expect(asked).toEqual(['https://cria.example.com/under'])
	})
})
