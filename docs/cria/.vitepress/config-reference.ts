import {readFileSync} from 'node:fs'
import {fileURLToPath} from 'node:url'

// Builds the Vikunja settings reference as Markdown from config-raw.json at the
// repo root, the same file the sample config is generated from, so the page
// never drifts. It's Markdown, not a component, so local search indexes it.
const source = fileURLToPath(new URL('../../../config-raw.json', import.meta.url))

/** The placeholder a page uses to pull in the reference. */
export const configReferenceMarker = '<!-- cria:config-reference -->'

interface RawNode {
	key?: string
	default_value?: string
	comment?: string
	children?: RawNode[]
}

interface Entry {
	path: string[]
	comment: string
	// Undefined for a group of settings, which has no value of its own.
	value?: string
}

// Upstream's comments are light Markdown (code spans, bold, <br/>) with stray
// angle brackets like <provider key>. Keep the Markdown, turn <br/> into line
// breaks, and escape any other angle brackets outside code spans.
function commentToMarkdown(comment: string): string {
	return comment
		.split('\n')
		.map(line => line.trim())
		.join('\n')
		.split(/(`[^`]*`)/)
		.map((part, i) => i % 2 === 1
			? part
			: part
				.replace(/<br\s*\/?>\n?/g, '\u0000')
				.replace(/</g, '&lt;')
				.replace(/>/g, '&gt;')
				.replace(/\n/g, ' ')
				.replace(/\u0000/g, '<br>\n'))
		.join('')
}

function code(text: string): string {
	// A code span needs a fence longer than any backtick run inside it.
	const longest = Math.max(0, ...(text.match(/`+/g) ?? []).map(run => run.length))
	const fence = '`'.repeat(longest + 1)
	const pad = text.startsWith('`') || text.endsWith('`') ? ' ' : ''
	return `${fence}${pad}${text}${pad}${fence}`
}

function collect(node: RawNode, parents: string[], out: Entry[]) {
	const path = [...parents, node.key ?? '']
	const children = node.children ?? []
	// Children without keys are the items of a list setting (like
	// cors.origins), so the node itself is the setting and they are its default.
	const isList = children.length > 0 && children.every(child => child.key === undefined)
	if (children.length > 0 && !isList) {
		if (node.comment) {
			out.push({path, comment: node.comment})
		}
		children.forEach(child => collect(child, path, out))
		return
	}
	out.push({
		path,
		comment: node.comment ?? '',
		value: isList
			? children.map(child => child.default_value ?? '').join(', ')
			: node.default_value ?? '',
	})
}

function renderEntry(entry: Entry): string {
	const lines = [`<div class="cria-config__option">`, '', `### ${code(entry.path.join('.'))}`, '']
	if (entry.comment) {
		lines.push(commentToMarkdown(entry.comment), '')
	}
	if (entry.value !== undefined) {
		lines.push(
			`- Default: ${entry.value ? code(entry.value) : 'none'}`,
			`- Environment: ${code('VIKUNJA_' + entry.path.join('_').toUpperCase())}`,
			'',
		)
	}
	lines.push('</div>', '')
	return lines.join('\n')
}

export function configReferenceMarkdown(): string {
	const raw: RawNode = JSON.parse(readFileSync(source, 'utf8'))
	return (raw.children ?? []).map(section => {
		const entries: Entry[] = []
		;(section.children ?? []).forEach(child => collect(child, [section.key ?? ''], entries))
		const intro = section.comment ? `${commentToMarkdown(section.comment)}\n\n` : ''
		return `## ${section.key}\n\n${intro}${entries.map(renderEntry).join('\n')}`
	}).join('\n')
}
