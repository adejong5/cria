import {computed, type ComputedRef, inject, type InjectionKey, provide} from 'vue'
import {type RouteLocationNormalizedLoaded, type RouteLocationRaw, useRoute, useRouter} from 'vue-router'

// The screen that shows isn't always the address's own: a task has an
// address (/tasks/12) and is a panel over the screen it was opened from.
// What goes by the screen (which entry the navigation marks, which list
// quick add puts a task in) asks here. `useRoute()` stays the address.

const SCREEN: InjectionKey<ComputedRef<RouteLocationNormalizedLoaded>> = Symbol('screen')

/** Says which screen shows, to everything inside the layout. */
export function provideScreen(screen: ComputedRef<RouteLocationNormalizedLoaded>): void {
	provide(SCREEN, screen)
}

/** The screen that shows: the address's own where nothing says otherwise. */
export function useScreen(): ComputedRef<RouteLocationNormalizedLoaded> {
	const route = useRoute()
	return inject(SCREEN, computed(() => route))
}

/** Whether a link leads to the screen that shows: the navigation marks that one. */
export function useShown(): (to: RouteLocationRaw) => boolean {
	const screen = useScreen()
	const router = useRouter()
	return to => router.resolve(to).path === screen.value.path
}
