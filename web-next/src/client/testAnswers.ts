// For tests: the answers of a stand-in server.

/** An answer with a body, as the server sends one. */
export function json(value: unknown, status = 200): Response {
	return new Response(JSON.stringify(value), {status, headers: {'Content-Type': 'application/json'}})
}

/** An answer that says what went wrong, as the server sends one. */
export function problem(status: number, detail: string, code?: number): Response {
	return new Response(JSON.stringify({status, detail, ...(code === undefined ? {} : {code})}), {status, headers: {'Content-Type': 'application/problem+json'}})
}
