import {inert, safeHtml} from '@/notes/html'

// A comment is HTML, as the classic app's editor writes it. Here one is
// written as plain text with mentions, and sent as that HTML: paragraphs,
// and a mention the way the server looks for it (<mention-user>).

/** Someone who can be mentioned: a person who can see the task. */
export interface Mentionable {
	username: string
	name?: string
}

/**
 * A comment made safe to show, by the rules a task's notes are shown by
 * (notes/html.ts): markup in it can't run and loads nothing. A mention
 * is an empty element of its own kind; it is shown as the name it has.
 */
export function shownComment(html: string): string {
	const template = inert(html)
	for (const mention of template.content.querySelectorAll('mention-user')) {
		// Made in the template's own document, like everything else in it.
		const strong = template.content.ownerDocument.createElement('strong')
		strong.textContent = `@${mention.getAttribute('data-label') || mention.getAttribute('data-id') || ''}`
		mention.replaceWith(strong)
	}
	// Read back as text from where it is: it stays out of the page.
	return safeHtml(template.innerHTML)
}

/**
 * A comment as the text it was written as here, or null when it has
 * more than that (bold, a list, a link, written in the classic app):
 * changed from here, it would lose it.
 */
export function asText(html: string): string | null {
	const lines: string[] = []
	for (const node of inert(html).content.childNodes) {
		if (node.nodeType === Node.TEXT_NODE && !node.textContent?.trim()) {
			continue
		}
		if (!(node instanceof Element) || node.tagName !== 'P' || node.attributes.length) {
			return null
		}
		let line = ''
		for (const part of node.childNodes) {
			if (part.nodeType === Node.TEXT_NODE) {
				line += part.textContent ?? ''
			} else if (part instanceof Element && part.tagName === 'BR' && !part.attributes.length) {
				line += '\n'
			} else if (part instanceof Element && part.tagName === 'MENTION-USER' && !part.children.length && part.getAttribute('data-id')) {
				// Empty, as the editors write it, or with the name as text in it, as the server does. Who it is is in data-id.
				line += `@${part.getAttribute('data-id')}`
			} else {
				return null
			}
		}
		lines.push(line)
	}
	return lines.join('\n')
}

/**
 * The people a comment mentions already, as it says them. A change to
 * the comment keeps them, also one who isn't among the people now (the
 * list of them didn't load, or they left the list): leaving out the
 * mention would be a change no one made.
 */
export function mentionsOf(html: string): Mentionable[] {
	return [...inert(html).content.querySelectorAll('mention-user')].flatMap(mention => {
		const username = mention.getAttribute('data-id')
		return username ? [{username, name: mention.getAttribute('data-label') || undefined}] : []
	})
}

function escaped(text: string): string {
	return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

/** An @ that starts a mention: at the start, or after a space or an opening mark. Not the one in an address. */
const AT = /(^|[\s(["'])@([^\s@]+)/g

/** The person a written name is, if it is one of them: as written, or with the marks after it left off ("@sam," is sam). */
function mentioned(written: string, people: readonly Mentionable[]): {who: Mentionable, rest: string} | null {
	for (let length = written.length; length > 0; length--) {
		const name = written.slice(0, length)
		const who = people.find(each => each.username === name) ?? people.find(each => each.username.toLowerCase() === name.toLowerCase())
		if (who) {
			return {who, rest: written.slice(length)}
		}
		// Only marks are left off the end: "@samuel" isn't sam.
		if (/[\p{L}\p{N}_]/u.test(written[length - 1]!)) {
			return null
		}
	}
	return null
}

/**
 * What was written, as the HTML it is sent as: a paragraph for each
 * line, everything in it as text, and the people named with an @ as
 * mentions, which is what tells them.
 */
export function asHtml(text: string, people: readonly Mentionable[]): string {
	return text.replace(/\r\n?/g, '\n').trim().split('\n').map(line => {
		let html = ''
		let from = 0
		for (const match of line.matchAll(AT)) {
			const found = mentioned(match[2]!, people)
			if (!found) {
				continue
			}
			const at = match.index + match[1]!.length
			html += escaped(line.slice(from, at))
				+ `<mention-user data-id="${escaped(found.who.username)}" data-label="${escaped(found.who.name || found.who.username)}"></mention-user>`
			from = at + 1 + match[2]!.length - found.rest.length
		}
		return `<p>${html}${escaped(line.slice(from))}</p>`
	}).join('')
}

/**
 * The name being written at the caret, after an @, for offering the
 * people it could be; null when the caret isn't in one.
 */
export function mentionAt(text: string, caret: number): {from: number, letters: string} | null {
	const before = text.slice(0, caret)
	const found = /(^|[\s(["'])@([^\s@]*)$/.exec(before)
	return found ? {from: caret - found[2]!.length - 1, letters: found[2]!} : null
}

/** The people a few written letters could be: by the start of a username or of a word of a name. */
export function suggested(letters: string, people: readonly Mentionable[], most = 6): Mentionable[] {
	const wanted = letters.toLowerCase()
	return people.filter(each => each.username.toLowerCase().startsWith(wanted)
		|| (each.name ?? '').toLowerCase().split(/\s+/).some(word => word.startsWith(wanted))).slice(0, most)
}
