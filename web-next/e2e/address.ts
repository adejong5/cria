/** Where the server of a run listens: for the configuration, which starts it, and for the tests' own calls of its API. */
export const PORT = Number(process.env.CRIA_E2E_PORT ?? 3478)
export const ADDRESS = `http://127.0.0.1:${PORT}`
