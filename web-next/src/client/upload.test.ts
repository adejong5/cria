import {afterEach, describe, expect, it, vi} from 'vitest'
import {uploadFetch} from '@/client/upload'

/** What a browser's XMLHttpRequest is given, and a way to answer it as a server or a network would. */
class Sender {
	static made: Sender[] = []
	method = ''
	url = ''
	withCredentials = false
	responseType = ''
	headers: Record<string, string> = {}
	body: unknown
	stopped = false
	status = 0
	statusText = ''
	response: Blob | null = null
	said = ''
	upload: {onprogress?: (event: {lengthComputable: boolean, loaded: number, total: number}) => void} = {}
	onload?: () => void
	onerror?: () => void
	onabort?: () => void

	constructor() {
		Sender.made.push(this)
	}

	open(method: string, url: string): void {
		this.method = method
		this.url = url
	}

	setRequestHeader(name: string, value: string): void {
		this.headers[name.toLowerCase()] = value
	}

	getAllResponseHeaders(): string {
		return this.said
	}

	send(body: unknown): void {
		this.body = body
	}

	abort(): void {
		this.stopped = true
		this.onabort?.()
	}

	answer(status: number, body: string | null, said = ''): void {
		this.status = status
		this.response = body === null ? null : new Blob([body])
		this.said = said
		this.onload?.()
	}
}

function sending(init: RequestInit = {}) {
	Sender.made = []
	vi.stubGlobal('XMLHttpRequest', Sender)
	const form = new FormData()
	form.append('files', new File(['abc'], 'a.txt'))
	const progress: string[] = []
	const answer = uploadFetch(() => form, (sent, of) => progress.push(`${sent}/${of}`))(
		new Request('http://cria.test/api/v2/tasks/5/attachments', {method: 'POST', ...init}),
	)
	// Looked at only when a test asks: one that fails isn't left unhandled meanwhile.
	answer.catch(() => {})
	return {answer, form, progress, sender: Sender.made[0]}
}

afterEach(() => vi.unstubAllGlobals())

describe('the upload transport', () => {
	it('sends the client\'s own request: its address, method and headers, with the form as it is', () => {
		const {sender, form} = sending({headers: {Authorization: 'Bearer abc', 'Content-Type': 'multipart/form-data', Accept: 'application/json'}})
		expect(sender).toMatchObject({method: 'POST', url: 'http://cria.test/api/v2/tasks/5/attachments', responseType: 'blob', withCredentials: false})
		expect(sender!.body).toBe(form)
		// The form's kind is left to the browser, which knows the boundary between its parts.
		expect(sender!.headers).toEqual({authorization: 'Bearer abc', accept: 'application/json'})
	})

	it('says how far it is, when the browser knows', () => {
		const {sender, progress} = sending()
		sender!.upload.onprogress?.({lengthComputable: true, loaded: 1, total: 3})
		sender!.upload.onprogress?.({lengthComputable: false, loaded: 2, total: 0})
		sender!.upload.onprogress?.({lengthComputable: true, loaded: 3, total: 3})
		expect(progress).toEqual(['1/3', '3/3'])
	})

	it('gives the answer back as fetch would: its status, headers and body', async () => {
		const {sender, answer} = sending()
		sender!.answer(201, '{"success":[]}', 'Content-Type: application/json\r\nX-Other: a: b\r\n')
		const got = await answer
		expect(got.status).toBe(201)
		expect(got.headers.get('content-type')).toBe('application/json')
		expect(got.headers.get('x-other')).toBe('a: b')
		expect(await got.json()).toEqual({success: []})
	})

	it('gives an answer that has no body none', async () => {
		const {sender, answer} = sending()
		sender!.answer(204, null)
		const got = await answer
		expect(got.status).toBe(204)
		expect(await got.text()).toBe('')
	})

	it('fails as fetch does when the network does', async () => {
		const {sender, answer} = sending()
		sender!.onerror?.()
		await expect(answer).rejects.toBeInstanceOf(TypeError)
	})

	it('stops when the request is cancelled, and says so as fetch does', async () => {
		const stop = new AbortController()
		const {sender, answer} = sending({signal: stop.signal})
		stop.abort()
		expect(sender!.stopped).toBe(true)
		await expect(answer).rejects.toMatchObject({name: 'AbortError'})
	})

	it('sends nothing for a request that was cancelled before it began', async () => {
		const stop = new AbortController()
		stop.abort()
		const {sender, answer} = sending({signal: stop.signal})
		await expect(answer).rejects.toMatchObject({name: 'AbortError'})
		expect(sender!.body).toBeUndefined()
	})
})
