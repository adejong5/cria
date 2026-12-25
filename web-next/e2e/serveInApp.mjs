// Serves the build for the Android app over https, for the end-to-end tests
// that run it under the origin it has inside the app, https://localhost
// (playwright.config.ts, the `inapp` project). Every address that is no
// file gets the app's page, as in the app.
//
//   node e2e/serveInApp.mjs <folder> <port>
//
// The certificate is made for the run and trusted by nothing: the tests'
// browser is told not to mind.
import {execFileSync} from 'node:child_process'
import fs from 'node:fs'
import https from 'node:https'
import path from 'node:path'
import {fileURLToPath} from 'node:url'

const root = path.resolve(process.argv[2])
const port = Number(process.argv[3])
const kept = path.join(path.dirname(fileURLToPath(import.meta.url)), '.run', 'inapp')
const key = path.join(kept, 'key.pem')
const cert = path.join(kept, 'cert.pem')

// A new one each time: one left by an earlier run may have run out.
fs.rmSync(kept, {recursive: true, force: true})
fs.mkdirSync(kept, {recursive: true})
try {
	execFileSync('openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=localhost', '-addext', 'subjectAltName=DNS:localhost', '-keyout', key, '-out', cert], {stdio: 'ignore'})
} catch (error) {
	// Playwright starts this for every run, whichever tests are run, and
	// waits for it. Said in words, since the wait says nothing.
	console.error('The end-to-end tests need the `openssl` program, to make a certificate for https://localhost.', error)
	process.exit(1)
}

const types = {
	'.html': 'text/html; charset=utf-8',
	'.js': 'text/javascript',
	'.css': 'text/css',
	'.svg': 'image/svg+xml',
	'.png': 'image/png',
	'.woff2': 'font/woff2',
	'.webmanifest': 'application/manifest+json',
}

https.createServer({key: fs.readFileSync(key), cert: fs.readFileSync(cert)}, (request, response) => {
	// Whatever is no file of the build is the app's page, as in the app: so
	// is an address that can't be read.
	let file = path.join(root, 'index.html')
	try {
		const asked = path.join(root, path.normalize(decodeURIComponent(new URL(request.url ?? '/', 'https://localhost').pathname)))
		if (asked.startsWith(root + path.sep) && fs.existsSync(asked) && !fs.statSync(asked).isDirectory()) {
			file = asked
		}
	} catch {
		// The page, then.
	}
	response.writeHead(200, {'Content-Type': types[path.extname(file)] ?? 'application/octet-stream'})
	fs.createReadStream(file).on('error', () => response.destroy()).pipe(response)
}).listen(port, '127.0.0.1')
