/**
 * Opens an address outside the app: the server's own site, for signing in
 * and for the pages only it has. In the Android app that is a browser on
 * top of the app (set by the app's shell with `openOutsideWith`). Where
 * this build runs in a browser itself, it is the same window.
 */
let open: (address: string) => void = address => window.location.assign(address)

export function openOutside(address: string): void {
	open(address)
}

export function openOutsideWith(how: (address: string) => void): void {
	open = how
}
