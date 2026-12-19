import DOMPurify from 'dompurify'

// A task's notes are rich text: HTML, as the classic app's editor writes
// it. Other people write it too (a shared list, the API), so it is never
// shown as it comes.

/**
 * What this app's editor can hold. Notes with anything else in them (a
 * table, an image, a mention) would lose it when saved from here.
 */
const HELD = new Set([
	'p', 'br', 'hr', 'strong', 'b', 'em', 'i', 's', 'del', 'strike', 'u', 'code', 'pre', 'blockquote',
	'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'ul', 'ol', 'li', 'a',
	// A checklist's items, as the editor writes them.
	'label', 'input', 'span', 'div',
])

/**
 * The attributes the editor keeps, by tag. Anything else on an element
 * would be dropped by a save from here, or (a class, an id, a style) is
 * nothing notes should carry: such notes aren't edited.
 */
const KEPT: Record<string, readonly string[]> = {
	a: ['href', 'target', 'rel'],
	ol: ['start', 'type'],
	ul: ['data-type'],
	li: ['data-type', 'data-checked', 'data-task-id'],
	input: ['type', 'checked'],
	// A code block's language: language-js.
	code: ['class'],
}

/** The addresses a link in the editor keeps. The classic editor has more (obsidian:, notion:). */
const LINKED = /^(https?:\/\/|ftp:\/\/|mailto:|tel:)/i

/**
 * Whether the editor keeps a link to this address. The editor is given
 * the same rule (NotesEditor), so it can't write a link that `editable`
 * then turns down, which would leave the notes shown and not edited.
 */
export function linkable(address: string): boolean {
	return LINKED.test(address)
}

/**
 * HTML someone else wrote, taken apart where it runs nothing and loads
 * nothing: a template's content belongs to a document of its own that is
 * never shown. Nothing of it may be put into the page's document before
 * it is made safe, not even into an element that isn't shown: an image
 * there starts to load, and what it carries for when that fails runs.
 */
export function inert(html: string): HTMLTemplateElement {
	const template = document.createElement('template')
	template.innerHTML = html
	return template
}

/** Whether notes have only what this app's editor can hold, so that saving them from here loses nothing. */
export function editable(html: string): boolean {
	for (const element of inert(html).content.querySelectorAll('*')) {
		const tag = element.tagName.toLowerCase()
		if (!HELD.has(tag)) {
			return false
		}
		// The classic editor marks its own kinds of content this way: a mention, a link to a task.
		const kind = element.getAttribute('data-type')
		if (kind !== null && kind !== 'taskList' && kind !== 'taskItem') {
			return false
		}
		if ((tag === 'span' || tag === 'div' || tag === 'label' || tag === 'input') && !element.closest('li[data-type="taskItem"]')) {
			return false
		}
		for (const {name, value} of element.attributes) {
			if (!KEPT[tag]?.includes(name)) {
				return false
			}
			if (tag === 'a' && name === 'href' && !LINKED.test(value.trim())) {
				return false
			}
			if (tag === 'input' && name === 'type' && value !== 'checkbox') {
				return false
			}
			if (tag === 'code' && name === 'class' && !/^language-[\w+#.-]+$/.test(value)) {
				return false
			}
		}
	}
	return true
}

/** Whether notes say anything: an editor leaves an empty paragraph behind. */
export function hasText(html: string | undefined | null): boolean {
	return (inert(html ?? '').content.textContent ?? '').trim() !== ''
}

/** This module's own sanitiser: its rules are added to no other. */
let purify: ReturnType<typeof DOMPurify> | undefined

/** What shown notes are made of: text and its marks, lists, links, a checklist, a table. */
const SHOWN_TAGS = [
	'p', 'br', 'hr', 'strong', 'b', 'em', 'i', 's', 'del', 'strike', 'u', 'code', 'pre', 'blockquote', 'sub', 'sup', 'mark',
	'h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'ul', 'ol', 'li', 'a', 'label', 'input', 'span', 'div',
	'table', 'thead', 'tbody', 'tfoot', 'tr', 'th', 'td',
]

/**
 * And the attributes they keep: named one by one. Not a class, an id or
 * any other data-: the app's own style sheet and hooks go by those, and
 * notes written by someone else could dress up as part of the app (a
 * link laid over the whole window).
 */
const SHOWN_ATTRS = ['href', 'type', 'checked', 'start', 'colspan', 'rowspan', 'data-type', 'data-checked']

/**
 * Notes made safe to show: no scripts, no styles, nothing that loads from
 * elsewhere when it is merely looked at (an image tells its server who
 * reads the task), nothing that says how it looks. Links open in a tab of
 * their own.
 */
export function safeHtml(html: string): string {
	if (!purify) {
		purify = DOMPurify(window)
		purify.addHook('afterSanitizeAttributes', node => {
			if (node.tagName === 'A') {
				node.setAttribute('target', '_blank')
				node.setAttribute('rel', 'noopener noreferrer nofollow')
			}
			if (node.tagName === 'INPUT') {
				// A checklist's box, shown as it is: ticking it here would save nothing.
				node.setAttribute('disabled', '')
			}
		})
		purify.addHook('uponSanitizeElement', (node, data) => {
			if (data.tagName === 'img' && node.parentNode) {
				const alt = (node as Element).getAttribute?.('alt')
				node.parentNode.replaceChild(document.createTextNode(alt ? `[image: ${alt}]` : '[image]'), node)
			}
			// The one field notes have is a checklist's box: any other (one that is
			// an image loads it) is taken out.
			if (data.tagName === 'input' && node.parentNode && (node as Element).getAttribute?.('type') !== 'checkbox') {
				node.parentNode.removeChild(node)
			}
		})
	}
	return purify.sanitize(html, {
		ALLOWED_TAGS: SHOWN_TAGS,
		// Nothing that is left has an address to load from: a link's is followed only on a click.
		ALLOWED_ATTR: SHOWN_ATTRS,
		ALLOW_DATA_ATTR: false,
		ALLOW_ARIA_ATTR: false,
	})
}
