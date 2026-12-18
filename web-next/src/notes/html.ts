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

function parsed(html: string): DocumentFragment {
	const template = document.createElement('template')
	// A template's content runs nothing and loads nothing.
	template.innerHTML = html
	return template.content
}

/** Whether notes have only what this app's editor can hold, so that saving them from here loses nothing. */
export function editable(html: string): boolean {
	for (const element of parsed(html).querySelectorAll('*')) {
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
	}
	return true
}

/** Whether notes say anything: an editor leaves an empty paragraph behind. */
export function hasText(html: string | undefined | null): boolean {
	return (parsed(html ?? '').textContent ?? '').trim() !== ''
}

/** This module's own sanitiser: its rules are added to no other. */
let purify: ReturnType<typeof DOMPurify> | undefined

/**
 * Notes made safe to show: no scripts, no styles, nothing that loads from
 * elsewhere when it is merely looked at (an image tells its server who
 * reads the task). Links open in a tab of their own.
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
		USE_PROFILES: {html: true},
		FORBID_TAGS: ['style', 'form', 'img', 'picture', 'source', 'video', 'audio', 'button', 'select', 'textarea'],
		// Nothing that is left has an address to load from: a link's is followed only on a click.
		FORBID_ATTR: ['style', 'src', 'srcset', 'lowsrc', 'dynsrc', 'background', 'poster', 'action', 'formaction', 'ping'],
	})
}
