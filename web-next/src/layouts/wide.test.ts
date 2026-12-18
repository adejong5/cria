import {afterEach, describe, expect, it, vi} from 'vitest'
import {effectScope} from 'vue'
import {useWide, WIDE} from '@/layouts/wide'

afterEach(() => vi.unstubAllGlobals())

/** A window that says how wide it is, and can be made narrower. */
function window_(matches: boolean) {
	const listeners = new Set<(event: MediaQueryListEvent) => void>()
	const asked: string[] = []
	vi.stubGlobal('matchMedia', (query: string) => {
		asked.push(query)
		return {
			matches,
			addEventListener: (_name: string, listener: (event: MediaQueryListEvent) => void) => listeners.add(listener),
			removeEventListener: (_name: string, listener: (event: MediaQueryListEvent) => void) => listeners.delete(listener),
		}
	})
	return {asked, listeners, resize: (now: boolean) => listeners.forEach(listener => listener({matches: now} as MediaQueryListEvent))}
}

describe('useWide', () => {
	it('says whether the window has room for the sidebar, and follows it', () => {
		const screen = window_(false)
		const scope = effectScope()
		const wide = scope.run(() => useWide())!
		expect(screen.asked).toEqual([WIDE])
		expect(wide.value).toBe(false)

		screen.resize(true)
		expect(wide.value).toBe(true)

		scope.stop()
		expect(screen.listeners.size).toBe(0)
	})

	it('leaves it to the sidebar\'s own style where the browser can\'t say', () => {
		vi.stubGlobal('matchMedia', undefined)
		const scope = effectScope()
		expect(scope.run(() => useWide())!.value).toBe(true)
		scope.stop()
	})
})
