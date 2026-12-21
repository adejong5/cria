import {execSync} from 'node:child_process'
import {dirname, relative, resolve} from 'node:path'
import {fileURLToPath} from 'node:url'
import {defineConfig} from 'vitepress'
import {configReferenceMarker, configReferenceMarkdown} from './config-reference'

// Served from the root of its own host by default. Set DOCS_BASE (for example
// /docs/) when the site lives under a path.
const base = process.env.DOCS_BASE ?? '/'
// The repo's GitHub URL, for edit links. It comes from the build rather than
// being written here, so the repo stays free of account names: GitHub Actions
// sets GITHUB_REPOSITORY, and local builds read the git remote.
function githubRepoUrl(): string | undefined {
	if (process.env.GITHUB_REPOSITORY) {
		return `${process.env.GITHUB_SERVER_URL ?? 'https://github.com'}/${process.env.GITHUB_REPOSITORY}`
	}
	try {
		const remote = execSync('git config --get remote.origin.url', {encoding: 'utf8'}).trim()
		const match = remote.match(/github\.com[:/](.+?)(?:\.git)?$/)
		return match ? `https://github.com/${match[1]}` : undefined
	} catch {
		return undefined
	}
}

const repo = githubRepoUrl()

// Keep the flat files the repo links to (config.md, google.md, backend.md,
// contributing.md) where they are, but give them tidy URLs.
const rewrites: Record<string, string> = {
	'config.md': 'self-hosting/cria-settings.md',
	'google.md': 'self-hosting/google-calendar.md',
	'contributing.md': 'development/contributing.md',
	'backend.md': 'development/backend.md',
}
const docsRoot = fileURLToPath(new URL('..', import.meta.url))
const repoRoot = resolve(docsRoot, '../..')

// Rewrites relative links on the source side, where they were written:
// - Links to repo files outside docs/cria (CRIA.md, AGENTS.md) work on GitHub
//   but don't exist on the site, so they point at the file on GitHub instead.
// - Links between docs pages are made absolute, through the rewrites above,
//   so they still work from a page whose URL a rewrite moved.
function rewriteLink(href: string, sourceFile: string): string | undefined {
	if (/^[a-z]+:|^[/#]/i.test(href)) {
		return undefined
	}
	const [path, hash] = href.split('#')
	const target = resolve(dirname(sourceFile), path)
	const fromDocs = relative(docsRoot, target)
	const suffix = hash ? `#${hash}` : ''
	if (fromDocs.startsWith('..')) {
		return repo ? `${repo}/blob/main/${relative(repoRoot, target)}${suffix}` : undefined
	}
	if (!fromDocs.endsWith('.md')) {
		return undefined
	}
	const page = (rewrites[fromDocs] ?? fromDocs).replace(/(^|\/)index\.md$/, '$1').replace(/\.md$/, '')
	return `/${page}${suffix}`
}

export default defineConfig({
	title: 'Cria',
	titleTemplate: ':title · Cria docs',
	description: 'An AI-assisted to-do list for your household, running on your own hardware.',
	lang: 'en-US',
	base,
	cleanUrls: true,
	lastUpdated: true,
	srcExclude: ['README.md', 'node_modules/**'],
	// Without a GitHub URL, links to repo files outside docs/cria can't be
	// rewritten (see rewriteLink), so let the build through instead of failing.
	ignoreDeadLinks: repo ? false : [/(^|\/)\.\.\//],
	rewrites,

	head: [
		['link', {rel: 'icon', type: 'image/svg+xml', href: `${base}logo.svg`}],
		['meta', {name: 'theme-color', content: '#2F6B4F'}],
	],

	markdown: {
		config(md) {
			// Expand the settings reference before parsing, so it's ordinary
			// Markdown on the page and in the search index alike.
			md.core.ruler.before('normalize', 'cria-config-reference', state => {
				if (state.src.includes(configReferenceMarker)) {
					state.src = state.src.replace(configReferenceMarker, () => configReferenceMarkdown())
				}
			})
			md.core.ruler.push('cria-links', state => {
				// realPath is the file on disk when a rewrite moved the page's URL.
				const sourceFile: string | undefined = state.env.realPath ?? state.env.path
				if (!sourceFile) {
					return
				}
				for (const block of state.tokens) {
					for (const token of block.children ?? []) {
						if (token.type !== 'link_open') {
							continue
						}
						const link = rewriteLink(token.attrGet('href') ?? '', sourceFile)
						if (link) {
							token.attrSet('href', link)
						}
					}
				}
			})
		},
	},

	themeConfig: {
		logo: '/logo.svg',
		siteTitle: 'Cria',

		nav: [
			{text: 'Get started', link: '/getting-started/'},
			{text: 'Using Cria', link: '/guide/adding-tasks'},
			{text: 'Running Cria', link: '/self-hosting/'},
			{text: 'Development', link: '/development/'},
		],

		sidebar: [
			{
				text: 'Get started',
				items: [
					{text: 'What Cria is', link: '/getting-started/'},
					{text: 'A quick tour', link: '/getting-started/tour'},
					{text: 'Roadmap', link: '/getting-started/roadmap'},
				],
			},
			{
				text: 'Using Cria',
				items: [
					{text: 'Adding tasks', link: '/guide/adding-tasks'},
					{text: "A task's details", link: '/guide/task-details'},
					{text: 'Due dates and reminders', link: '/guide/dates-and-reminders'},
					{text: 'Repeating tasks', link: '/guide/repeating-tasks'},
					{text: 'Subtasks', link: '/guide/subtasks'},
					{text: 'Comments', link: '/guide/comments'},
					{text: 'Attachments', link: '/guide/attachments'},
					{text: 'Lists, groups and sorting', link: '/guide/lists-and-sorting'},
					{text: 'Labels and filters', link: '/guide/labels-and-filters'},
					{text: 'Sharing and assignees', link: '/guide/sharing'},
					{text: 'Grocery lists', link: '/guide/grocery-lists'},
					{text: 'Calendar and Google', link: '/guide/calendar'},
					{text: 'Notifications', link: '/guide/notifications'},
					{text: 'Voice and AI', link: '/guide/voice-and-ai'},
					{text: 'Themes', link: '/guide/themes'},
					{text: 'Settings', link: '/guide/settings'},
					{text: 'Android app', link: '/guide/android'},
				],
			},
			{
				text: 'Running Cria',
				items: [
					{text: 'How it fits together', link: '/self-hosting/'},
					{text: 'Install with Docker', link: '/self-hosting/install'},
					{text: 'Remote access', link: '/self-hosting/remote-access'},
					{text: 'Cria settings', link: '/self-hosting/cria-settings'},
					{text: 'Vikunja settings', link: '/self-hosting/configuration'},
					{text: 'Ollama', link: '/self-hosting/ollama'},
					{text: 'Speech-to-text', link: '/self-hosting/whisper'},
					{text: 'Google Calendar setup', link: '/self-hosting/google-calendar'},
					{text: 'Push notifications setup', link: '/self-hosting/push'},
					{text: 'Home Assistant', link: '/self-hosting/home-assistant'},
					{text: 'Moving from Todoist', link: '/self-hosting/todoist'},
					{text: 'Backups and updates', link: '/self-hosting/backups'},
				],
			},
			{
				text: 'Development',
				items: [
					{text: 'Repo layout', link: '/development/'},
					{text: 'Local development', link: '/development/local-dev'},
					{text: 'Backend structure', link: '/development/backend'},
					{text: 'AI endpoints', link: '/development/ai-endpoints'},
					{text: 'Keeping up with Vikunja', link: '/development/upstream'},
					{text: 'Building the Android app', link: '/development/android'},
					{text: 'Contributing', link: '/development/contributing'},
					{text: 'Writing these docs', link: '/development/docs'},
				],
			},
		],

		search: {provider: 'local'},

		editLink: repo
			? {pattern: `${repo}/edit/main/docs/cria/:path`, text: 'Suggest a change to this page'}
			: undefined,

		socialLinks: repo ? [{icon: 'github', link: repo}] : [],

		outline: {level: [2, 3], label: 'On this page'},
		docFooter: {prev: 'Previous', next: 'Next'},
		lastUpdated: {text: 'Updated'},
		darkModeSwitchLabel: 'Dark mode',
		sidebarMenuLabel: 'Menu',
		returnToTopLabel: 'Back to top',
		notFound: {
			title: 'Nothing here',
			quote: 'This page wandered off. Let\'s get you back on track.',
			linkText: 'Take me home',
		},
	},
})
