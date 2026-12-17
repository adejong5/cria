import {fileURLToPath, URL} from 'node:url'
import {defineConfig, loadEnv} from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

// In development the app runs on Vite's own port and sends /api and /classic
// to a server started apart from it: CRIA_API_URL, or the server's default
// address.
export default defineConfig(({mode}) => {
	const env = loadEnv(mode, process.cwd(), 'CRIA_')
	const server = env.CRIA_API_URL || 'http://127.0.0.1:3456'
	return {
		plugins: [vue(), tailwindcss()],
		resolve: {
			alias: {'@': fileURLToPath(new URL('./src', import.meta.url))},
		},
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
			sourcemap: true,
		},
		test: {
			environment: 'happy-dom',
			include: ['src/**/*.test.ts'],
		},
	}
})
