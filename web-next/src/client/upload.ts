/** How far an upload is: bytes sent, of how many. */
export type Progress = (sent: number, of: number) => void

/**
 * A `fetch` for the generated client to send one upload with, that says
 * how far it is. The browser's own fetch doesn't; its older way of
 * asking does (XMLHttpRequest). The address, the method and the headers
 * are the ones the generated client made, sign-in included; the body is
 * the form `form` gives when it is time to send (the one the client
 * made), sent as it is and not copied into memory first.
 * It is cancelled by the request's own signal.
 */
export function uploadFetch(form: () => FormData | undefined, progress: Progress): typeof fetch {
	return (input, init) => new Promise<Response>((resolve, reject) => {
		const request = input instanceof Request ? input : new Request(input, init)
		// Not a request written by hand: this is what the generated client sends its own request with.
		// eslint-disable-next-line no-restricted-syntax -- the one way a browser says how far an upload is
		const sender = new XMLHttpRequest()
		sender.open(request.method, request.url)
		sender.withCredentials = request.credentials === 'include'
		request.headers.forEach((value, name) => {
			// The form's own kind, with the boundary between its parts, is set by the browser as it sends it.
			if (name.toLowerCase() !== 'content-type') {
				sender.setRequestHeader(name, value)
			}
		})
		sender.responseType = 'blob'
		sender.upload.onprogress = event => {
			if (event.lengthComputable) {
				progress(event.loaded, event.total)
			}
		}
		sender.onload = () => {
			const headers = new Headers()
			for (const line of sender.getAllResponseHeaders().trim().split(/[\r\n]+/)) {
				const at = line.indexOf(':')
				if (at > 0) {
					headers.append(line.slice(0, at).trim(), line.slice(at + 1).trim())
				}
			}
			// An answer without a body can't be given one.
			const empty = sender.status === 204 || sender.status === 205 || sender.status === 304
			resolve(new Response(empty ? null : sender.response as Blob, {status: sender.status, statusText: sender.statusText, headers}))
		}
		// As fetch says them.
		sender.onerror = () => reject(new TypeError('Failed to fetch'))
		sender.onabort = () => reject(new DOMException('The upload was cancelled.', 'AbortError'))
		if (request.signal.aborted) {
			reject(new DOMException('The upload was cancelled.', 'AbortError'))
			return
		}
		request.signal.addEventListener('abort', () => sender.abort(), {once: true})
		sender.send(form())
	})
}
