import 'vue-router'

declare module 'vue-router' {
	interface RouteMeta {
		/** Shown in the browser's tab. */
		title?: string
		/** Needs no sign-in, and is shown without the app's navigation. */
		public?: boolean
		/** Reads the person's settings (their time zone, their inbox): shown once those are loaded. */
		needsPerson?: boolean
	}
}
