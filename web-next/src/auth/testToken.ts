/** For tests: a token as the server makes them, without a real signature. */
export function makeToken(claims: {id?: number, type?: number, exp: number, sid?: string}): string {
	const part = (value: object) => btoa(JSON.stringify(value)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
	return `${part({alg: 'HS256', typ: 'JWT'})}.${part({type: 1, id: 1, ...claims})}.signature`
}

/** Seconds since 1970, `seconds` from now. */
export function fromNow(seconds: number): number {
	return Math.floor(Date.now() / 1000) + seconds
}
