/** Where the server of a run listens: for the configuration, which starts it, and for the tests' own calls of its API. */
export const PORT = Number(process.env.CRIA_E2E_PORT ?? 3478)
export const ADDRESS = `http://127.0.0.1:${PORT}`

/** Where the build for the Android app is served from in a run: another origin than the server's, as in the app. */
export const APP_PORT = Number(process.env.CRIA_E2E_APP_PORT ?? 3479)
export const APP_ADDRESS = `http://127.0.0.1:${APP_PORT}`

/** Where the same build is served over https, to be run under the origin it has inside the app (e2e/serveInApp.mjs). */
export const IN_APP_PORT = Number(process.env.CRIA_E2E_IN_APP_PORT ?? 3480)
