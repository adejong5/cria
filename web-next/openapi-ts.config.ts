// Generates the API client from the server's /api/v2 OpenAPI spec, with the
// same generator and options as upstream's app, so that the two clients read
// alike. See docs/cria/development/local-dev.md.
import {defineConfig} from '@hey-api/openapi-ts'

const input = process.env.VIKUNJA_OPENAPI_INPUT
if (!input) {
	throw new Error('VIKUNJA_OPENAPI_INPUT must point to the OpenAPI spec (go run ./pkg/routes/api/v2/cmd/openapi)')
}

export default defineConfig({
	input,
	output: 'src/client/generated',
	plugins: [
		'@hey-api/typescript',
		'@hey-api/sdk',
		{
			name: '@hey-api/client-fetch',
			throwOnError: true,
		},
	],
})
