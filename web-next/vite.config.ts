import {fileURLToPath, URL} from 'node:url'
import {defineConfig, loadEnv, type Plugin} from 'vite'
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
 * The types are said in src/quickadd/upstream.d.ts.
 */
function upstreamParser(): Plugin {
	const replaced: Record<string, string> = {
		'@/helpers/time/getDateWithTime': `${own}/quickadd/upstreamTime.ts`,
	}
	return {
		name: 'cria-upstream-parser',
		enforce: 'pre',
		async resolveId(source, importer, options) {
			const within = importer?.startsWith(upstream + '/') === true
			if (within && replaced[source] !== undefined) {
				return replaced[source]
			}
			let path: string | undefined
			if (source.startsWith('@upstream/')) {
				path = `${upstream}/${source.slice('@upstream/'.length)}`
			} else if (source.startsWith('@/')) {
				path = `${within ? upstream : own}/${source.slice(2)}`
			}
			return path === undefined ? null : this.resolve(path, importer, {...options, skipSelf: true})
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
		plugins: [upstreamParser(), vue(), tailwindcss()],
		server: {
			port: 4174,
			proxy: {
				'/api': {target: server, changeOrigin: true},
				// The classic app, which the server serves beside this one.
				'/classic': {target: server, changeOrigin: true},
			},
		},
		build: {
			outDir: 'dist',
		},
		test: {
			environment: 'happy-dom',
			include: ['src/**/*.test.ts'],
		},
	}
})
