import {defineConfig, devices} from '@playwright/test'
import {join} from 'node:path'
import {ADDRESS, APP_ADDRESS, APP_PORT, IN_APP_PORT, PORT} from './e2e/address'

// End-to-end tests of the app as it is served: the server's own binary, with
// the built app inside, on a database that is new for the run (the one
// before is removed when the next run starts). `pnpm run e2e:build` makes the binary; `pnpm run e2e` runs the
// tests. Every test signs up a person of its own, so none sees another's
// tasks and the order they run in doesn't matter.

// Where the server keeps its files for the run: emptied before it starts.
const home = join(import.meta.dirname, 'e2e/.run/home')

export default defineConfig({
	testDir: './e2e',
	// One at a time: the server's database is SQLite, where two sign-ups at
	// the same moment end in "database is locked" for one of them.
	workers: 1,
	forbidOnly: Boolean(process.env.CI),
	// In CI a test gets a second go, for the trace of a first that failed; one
	// that passes only then still fails the run, so that it is looked at.
	retries: process.env.CI ? 1 : 0,
	failOnFlakyTests: Boolean(process.env.CI),
	reporter: process.env.CI ? [['list'], ['html', {open: 'never'}]] : 'list',
	use: {
		baseURL: ADDRESS,
		// A failing test keeps what it did and what it looked like.
		trace: 'retain-on-failure',
		screenshot: 'only-on-failure',
		// The app's worker is for push only: nothing here depends on it.
		serviceWorkers: 'block',
		timezoneId: 'UTC',
		locale: 'en-US',
	},
	projects: [
		{name: 'desktop', testIgnore: /\/(app|inapp)\./, use: {...devices['Desktop Chrome'], viewport: {width: 1280, height: 800}}},
		{name: 'phone', testIgnore: /\/(app|inapp)\./, use: {...devices['Pixel 7']}},
		// The build for the Android app, served from another origin than
		// the server's, as it is in the app (e2e/app.*.spec.ts).
		{name: 'app', testMatch: /\/app\..*\.spec\.ts$/, use: {...devices['Pixel 7'], baseURL: APP_ADDRESS}},
		// The same build under the origin it has inside the app, https://localhost
		// (e2e/inapp.*.spec.ts): the browser is told that this name, on the
		// https port, is the server of e2e/serveInApp.mjs, whose certificate
		// nothing vouches for.
		{name: 'inapp', testMatch: /\/inapp\..*\.spec\.ts$/, use: {
			...devices['Pixel 7'],
			baseURL: 'https://localhost',
			ignoreHTTPSErrors: true,
			launchOptions: {args: [`--host-resolver-rules=MAP localhost:443 127.0.0.1:${IN_APP_PORT}`]},
		}},
	],
	webServer: [{
		command: `rm -rf '${home}' && mkdir -p '${home}' && exec ./e2e/.run/cria web`,
		url: `${ADDRESS}/api/v2/info`,
		reuseExistingServer: false,
		timeout: 60_000,
		stdout: 'ignore',
		stderr: 'pipe',
		env: {
			VIKUNJA_SERVICE_INTERFACE: `127.0.0.1:${PORT}`,
			VIKUNJA_SERVICE_PUBLICURL: `${ADDRESS}/`,
			VIKUNJA_SERVICE_ROOTPATH: home,
			VIKUNJA_DATABASE_TYPE: 'sqlite',
			VIKUNJA_DATABASE_PATH: join(home, 'cria.db'),
			VIKUNJA_FILES_BASEPATH: join(home, 'files'),
			// Not a secret: the server lives for the run, on this machine only.
			VIKUNJA_SERVICE_JWTSECRET: 'cria-e2e-not-a-secret',
			// Every test signs up and signs in: more of both than a person would.
			VIKUNJA_RATELIMIT_NOAUTHLIMIT: '100000',
			VIKUNJA_RATELIMIT_LIMIT: '100000',
			VIKUNJA_MAILER_ENABLED: 'false',
			// The same day everywhere: the browser's zone is UTC too.
			VIKUNJA_SERVICE_TIMEZONE: 'UTC',
			VIKUNJA_LOG_LEVEL: 'WARNING',
		},
	}, {
		command: `exec pnpm exec vite preview --host 127.0.0.1 --port ${APP_PORT} --strictPort`,
		url: APP_ADDRESS,
		env: {VITE_CRIA_APP: '1'},
		reuseExistingServer: false,
		timeout: 60_000,
		stdout: 'ignore',
		stderr: 'pipe',
	}, {
		command: `exec node e2e/serveInApp.mjs dist-app ${IN_APP_PORT}`,
		url: `https://127.0.0.1:${IN_APP_PORT}/`,
		ignoreHTTPSErrors: true,
		reuseExistingServer: false,
		timeout: 60_000,
		stdout: 'ignore',
		stderr: 'pipe',
	}],
})
