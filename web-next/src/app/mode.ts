/**
 * Whether this build is the one inside the Android app. There the app is
 * not served by a Cria server: its pages come out of the app itself, and
 * the server is wherever the person says it is (app/server.ts).
 *
 * Decided when the app is built (`pnpm run build:app`). The build a server
 * serves has the app's screens and sign-in as files of their own, which it
 * never asks for.
 */
export const IN_APP: boolean = import.meta.env.VITE_CRIA_APP === '1'
