/**
 * Where a task's panel is: over the whole screen on a phone, at the right
 * edge on a wider one, and beside the list where there is room for both.
 * The same for the panel and for what stands in its place.
 * Fixed to the screen, it keeps clear of the system's bars itself; beside
 * the list it is inside the page, which already does.
 */
export const PANEL_FRAME = 'fixed inset-0 z-20 flex flex-col bg-surface pb-[env(safe-area-inset-bottom)] pt-[env(safe-area-inset-top)] outline-none md:left-auto md:w-[30rem] md:border-l md:border-border md:shadow-xl xl:static xl:z-auto xl:shrink-0 xl:pt-0 xl:shadow-none'
