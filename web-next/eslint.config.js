import pluginVue from 'eslint-plugin-vue'
import js from '@eslint/js'
import vueTsEslintConfig from '@vue/eslint-config-typescript'

export default [
	{
		ignores: ['dist/**', 'src/client/generated/**'],
	},
	js.configs.recommended,
	...pluginVue.configs['flat/recommended'],
	...vueTsEslintConfig(),
	{
		rules: {
			'indent': ['error', 'tab', {SwitchCase: 1}],
			'vue/html-indent': ['error', 'tab'],
			'quotes': ['error', 'single', {avoidEscape: true}],
			'semi': ['error', 'never'],
			'comma-dangle': ['error', 'always-multiline'],
			// An optional prop without a default is undefined, which is what
			// TypeScript says it is.
			'vue/require-default-prop': 'off',
			// API access goes through the generated client and the query
			// modules on top of it, never a request written by hand.
			'no-restricted-globals': ['error', {
				name: 'fetch',
				message: 'Use the generated client (src/client).',
			}],
			'no-restricted-properties': ['error',
				...['window', 'globalThis', 'self'].map(object => ({
					object,
					property: 'fetch',
					message: 'Use the generated client (src/client).',
				})),
			],
			'no-restricted-syntax': ['error', {
				selector: "NewExpression[callee.name='XMLHttpRequest']",
				message: 'Use the generated client (src/client).',
			}],
		},
	},
]
