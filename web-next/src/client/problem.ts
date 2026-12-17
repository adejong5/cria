/**
 * What the API says when it refuses a request: a status, a sentence, and for
 * the server's own errors a numeric code (1011 is a wrong password).
 */
export class ApiProblem extends Error {
	readonly status: number
	readonly code: number | undefined
	/** What is wrong with single fields, when the request didn't validate. */
	readonly fields: readonly string[]

	constructor(status: number, detail: string, code?: number, fields: readonly string[] = []) {
		super(detail)
		this.name = 'ApiProblem'
		this.status = status
		this.code = code
		this.fields = fields
	}
}

/** The server could not be reached at all. */
export class Unreachable extends Error {
	constructor(cause: unknown) {
		super('The server can\'t be reached.', {cause})
		this.name = 'Unreachable'
	}
}

function text(value: unknown): string | undefined {
	return typeof value === 'string' && value.trim() !== '' ? value.trim() : undefined
}

/**
 * Makes one kind of error of everything a failed request can throw: the
 * API's problem document, an older `{message}` body from before the router,
 * a proxy's plain text, or a dropped connection. `request` is the request
 * that went out, when one did.
 */
export function toProblem(error: unknown, response: Response | undefined, request?: Request): Error {
	if (error instanceof ApiProblem || error instanceof Unreachable) {
		return error
	}
	if (!response) {
		// No answer. The server can't be reached when the request went
		// out and nothing came back, which is also what the TypeError of
		// `fetch` says. Anything else is not the network's doing (a
		// request given up on purpose, a mistake of ours before it was
		// sent) and stays what it is, so that it can be found.
		const givenUp = error instanceof Error && error.name === 'AbortError'
		if (!givenUp && (request !== undefined || error instanceof TypeError)) {
			return new Unreachable(error)
		}
		return error instanceof Error ? error : new Error(String(error))
	}
	const body: Record<string, unknown> = typeof error === 'object' && error !== null ? error as Record<string, unknown> : {}
	const fields = Array.isArray(body.errors)
		? body.errors.flatMap(entry => text((entry as {message?: unknown} | null)?.message) ?? [])
		: []
	return new ApiProblem(
		response.status,
		text(body.detail) ?? text(body.message) ?? text(error) ?? (response.statusText || `HTTP ${response.status}`),
		typeof body.code === 'number' ? body.code : undefined,
		fields,
	)
}

/** A sentence for the person, for an error of any kind. */
export function sayProblem(error: unknown, fallback = 'Something went wrong. Try again.'): string {
	if (error instanceof Unreachable) {
		return 'The server can\'t be reached. Check your connection and try again.'
	}
	if (error instanceof ApiProblem) {
		if (error.status === 429) {
			return 'Too many tries. Wait a moment and try again.'
		}
		if (error.status >= 500) {
			return 'The server has a problem. Try again in a moment.'
		}
		return [error.message, ...error.fields].join(' ')
	}
	return fallback
}
