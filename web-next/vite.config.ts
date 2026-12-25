import {readFileSync, statSync} from 'node:fs'
import {dirname, resolve} from 'node:path'
import {fileURLToPath, URL} from 'node:url'
import ts from 'typescript'
import {build, defineConfig, type InlineConfig, loadEnv, type Plugin} from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

const own = fileURLToPath(new URL('./src', import.meta.url))
const upstream = fileURLToPath(new URL('../frontend/src', import.meta.url))

/**
 * Quick add reads a task's text with upstream's parser, as it is in
 * frontend/, so that an upstream sync brings its fixes along: nothing is
 * copied. `@upstream/x` is frontend/src/x. Inside those files `@/x` is
 * upstream's own x, except the one module that would bring upstream's
 * stores with it: that one is Cria's (src/quickadd/upstreamTime.ts). A
 * file that asks for more than that fails the build, which is the point.
 *
 * Upstream's files are compiled here, one by one, and not by Vite: Vite
 * would read frontend/'s compiler settings for them, which need the
 * classic app's packages installed. The types are said in
 * src/quickadd/upstream.d.ts.
 */
function upstreamParser(): Plugin {
	// A name of its own for what comes from upstream, so that nothing else compiles it.
	const MARK = '\0upstream:'
	const replaced: Record<string, string> = {
		'@/helpers/time/getDateWithTime': `${own}/quickadd/upstreamTime.ts`,
	}
	return {
		name: 'cria-upstream-parser',
		enforce: 'pre',
		resolveId(source, importer, options) {
			const from = importer?.startsWith(MARK) ? importer.slice(MARK.length) : undefined
			if (from !== undefined && replaced[source] !== undefined) {
				return replaced[source]
			}
			let path: string
			if (source.startsWith('@upstream/')) {
				path = `${upstream}/${source.slice('@upstream/'.length)}`
			} else if (from !== undefined && source.startsWith('@/')) {
				path = `${upstream}/${source.slice(2)}`
			} else if (from !== undefined && source.startsWith('.')) {
				path = resolve(dirname(from), source)
			} else if (source.startsWith('@/')) {
				return this.resolve(`${own}/${source.slice(2)}`, importer, {...options, skipSelf: true})
			} else if (from !== undefined && /^[a-z@]/i.test(source)) {
				// A package, or a path this doesn't know: not something to bring in unseen.
				return this.error(`${from} asks for "${source}", which quick add doesn't take from upstream (web-next/vite.config.ts).`)
			} else {
				return null
			}
			const file = [path, `${path}.ts`, `${path}/index.ts`].find(each => statSync(each, {throwIfNoEntry: false})?.isFile())
			return file === undefined
				? this.error(`"${source}" isn't in upstream's files any more: ${path} (web-next/vite.config.ts).`)
				: MARK + file
		},
		load(id) {
			if (!id.startsWith(MARK)) {
				return null
			}
			const file = id.slice(MARK.length)
			this.addWatchFile(file)
			return ts.transpileModule(readFileSync(file, 'utf8'), {
				fileName: file,
				compilerOptions: {module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022},
			}).outputText
		},
	}
}

/**
 * The service worker is a program of its own, in one file at a fixed
 * address: /sw.js, which browsers ask for again to see whether it changed.
 * It is built apart from the app, from src/worker/sw.ts, into the same
 * dist/; in development it is built when it is asked for.
 */
function serviceWorker(): Plugin {
	const worker = (write: boolean): InlineConfig => ({
		configFile: false,
		publicDir: false,
		logLevel: 'warn',
		resolve: {alias: {'@': own}},
		build: {
			write,
			outDir: 'dist',
			emptyOutDir: false,
			copyPublicDir: false,
			rollupOptions: {
				input: `${own}/worker/sw.ts`,
				output: {format: 'iife', entryFileNames: 'sw.js'},
			},
		},
	})
	return {
		name: 'cria-service-worker',
		async closeBundle() {
			if (this.environment.mode === 'build') {
				await build(worker(true))
			}
		},
		configureServer(server) {
			// Built once, and again only after a file of the app changed: browsers ask for it often.
			let built: Promise<string> | undefined
			server.watcher.on('all', (_, file) => {
				if (file.startsWith(own)) {
					built = undefined
				}
			})
			server.middlewares.use('/sw.js', (_, response, next) => {
				built ??= build(worker(false)).then(made => {
					const output = Array.isArray(made) ? made[0] : made
					return output && 'output' in output ? output.output[0].code : ''
				})
				built.then(code => {
					response.setHeader('Content-Type', 'text/javascript')
					response.end(code)
				}, error => {
					built = undefined
					next(error)
				})
			})
		},
	}
}

// In development the app runs on Vite's own port and sends /api and /classic
// to a server started apart from it: CRIA_API_URL, or the server's default
// address.
export default defineConfig(({mode}) => {
	const env = loadEnv(mode, process.cwd(), 'CRIA_')
	const server = env.CRIA_API_URL || 'http://127.0.0.1:3456'
	return {
		plugins: [upstreamParser(), vue(), tailwindcss(), serviceWorker()],
		server: {
			port: 4174,
			proxy: {
				'/api': {target: server, changeOrigin: true},
				// The classic app, which the server serves beside this one.
				'/classic': {target: server, changeOrigin: true},
			},
		},
		// The app build, looked at (`VITE_CRIA_APP=1 vite preview`), is on its
		// own as it is in the app: nothing behind it answers for a server.
		...(process.env.VITE_CRIA_APP === '1' ? {preview: {proxy: {}}} : {}),
		build: {
			// The build for the Android app (`pnpm run build:app`, src/app/mode.ts)
			// goes beside the one the server serves, not over it.
			outDir: process.env.VITE_CRIA_APP === '1' ? 'dist-app' : 'dist',
		},
		test: {
			environment: 'happy-dom',
			include: ['src/**/*.test.ts'],
		},
	}
})
