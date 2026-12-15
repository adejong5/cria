import {readFileSync} from 'node:fs'
import {fileURLToPath} from 'node:url'
import {defineLoader} from 'vitepress'

// Builds the upstream settings reference from config-raw.json at the repo root,
// the same file the sample config is generated from, so the page never drifts.
const source = fileURLToPath(new URL('../../../config-raw.json', import.meta.url))

interface RawNode {
	key?: string
	default_value?: string
	comment?: string
	children?: RawNode[]
}

export interface ConfigOption {
	path: string
	env: string
	default: string
	comment: string
}

export interface ConfigSection {
	key: string
	comment: string
	options: ConfigOption[]
}

declare const data: ConfigSection[]
export {data}

function flatten(node: RawNode, parents: string[], out: ConfigOption[]) {
	const path = [...parents, node.key ?? '']
	// Children without keys are the items of a list setting (like
	// cors.origins), so the node itself is the setting and they are its default.
	const isList = node.children?.length && node.children.every(child => child.key === undefined)
	if (node.children?.length && !isList) {
		node.children.forEach(child => flatten(child, path, out))
		return
	}
	out.push({
		path: path.join('.'),
		env: 'VIKUNJA_' + path.join('_').toUpperCase(),
		default: isList
			? node.children!.map(child => child.default_value ?? '').join(', ')
			: node.default_value ?? '',
		comment: node.comment ?? '',
	})
}

export default defineLoader({
	watch: [source],
	load(): ConfigSection[] {
		const raw: RawNode = JSON.parse(readFileSync(source, 'utf8'))
		return (raw.children ?? []).map(section => {
			const options: ConfigOption[] = []
			;(section.children ?? []).forEach(child => flatten(child, [section.key ?? ''], options))
			return {key: section.key ?? '', comment: section.comment ?? '', options}
		})
	},
})
