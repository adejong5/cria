// @vitest-environment jsdom
import {describe, expect, it, vi} from 'vitest'
import {asHtml, asText, mentionAt, mentionsOf, shownComment, suggested} from '@/comments/text'

// The DOM's own, for the spies that look on while a comment is made ready.
const ParentAppend = Element.prototype.append
const appendChild = Node.prototype.appendChild
const insertBefore = Node.prototype.insertBefore
const insertAdjacentHTML = Element.prototype.insertAdjacentHTML
const innerHTML = Object.getOwnPropertyDescriptor(Element.prototype, 'innerHTML')!

const people = [{username: 'sam', name: 'Sam Doe'}, {username: 'robin'}, {username: 'j.doe', name: 'Jo "J" Doe'}]

describe('a comment that is shown', () => {
	it('is made safe: markup in it can\'t run and loads nothing', () => {
		const shown = shownComment('<p onclick="alert(1)">Hi<script>alert(1)</script><img src="https://example.com/x.png" onerror="alert(1)"><iframe src="https://example.com"></iframe></p><style>p{display:none}</style>')
		expect(shown).toBe('<p>Hi[image]</p>')
		expect(shownComment('<a href="javascript:alert(1)">x</a>')).not.toContain('javascript')
	})

	it('is never put into the page before it is safe: an image there would load, and run what it carries', () => {
		// Whatever is put into an element of the page's own document while a comment is made ready.
		// Everything is still done as it is: the spies only look on.
		const put: string[] = []
		const inPage = (element: Node) => element.ownerDocument === document
		const adopted = vi.spyOn(document, 'adoptNode')
		const imported = vi.spyOn(document, 'importNode')
		const spies = [
			vi.spyOn(Element.prototype, 'append').mockImplementation(function (this: Element, ...nodes) {
				if (inPage(this)) {
					put.push('append')
				}
				return ParentAppend.apply(this, nodes)
			}),
			vi.spyOn(Node.prototype, 'appendChild').mockImplementation(function <T extends Node>(this: Node, node: T): T {
				if (inPage(this)) {
					put.push('appendChild')
				}
				return appendChild.call(this, node) as T
			}),
			vi.spyOn(Node.prototype, 'insertBefore').mockImplementation(function <T extends Node>(this: Node, node: T, before: Node | null): T {
				if (inPage(this)) {
					put.push('insertBefore')
				}
				return insertBefore.call(this, node, before) as T
			}),
			vi.spyOn(Element.prototype, 'insertAdjacentHTML').mockImplementation(function (this: Element, where, html) {
				if (inPage(this)) {
					put.push('insertAdjacentHTML')
				}
				insertAdjacentHTML.call(this, where, html)
			}),
			// A template's own content is the one place that is inert.
			vi.spyOn(Element.prototype, 'innerHTML', 'set').mockImplementation(function (this: Element, html: string) {
				if (inPage(this) && !(this instanceof HTMLTemplateElement)) {
					put.push('innerHTML')
				}
				innerHTML.set!.call(this, html)
			}),
			adopted,
			imported,
		]
		let shown: string
		try {
			shown = shownComment('<p>Look<img src="https://example.com/x.png" onerror="alert(1)"> <mention-user data-id="sam"></mention-user></p>')
			expect(adopted).not.toHaveBeenCalled()
			expect(imported).not.toHaveBeenCalled()
		} finally {
			spies.forEach(spy => spy.mockRestore())
		}
		// It ran as it does: the comment came out whole.
		expect(shown).toBe('<p>Look[image] <strong>@sam</strong></p>')
		expect(put).toEqual([])
	})

	it('shows a mention by the name it has', () => {
		expect(shownComment('<p>Hi <mention-user data-id="sam" data-label="Sam Doe"></mention-user>!</p>')).toBe('<p>Hi <strong>@Sam Doe</strong>!</p>')
		expect(shownComment('<p><mention-user data-id="robin"></mention-user></p>')).toBe('<p><strong>@robin</strong></p>')
		// A name is text, whatever it says.
		expect(shownComment('<p><mention-user data-id="x" data-label="<img src=x onerror=alert(1)>"></mention-user></p>')).toBe('<p><strong>@&lt;img src=x onerror=alert(1)&gt;</strong></p>')
	})

	it('keeps what the classic app writes: marks, lists, links', () => {
		expect(shownComment('<p><strong>Bold</strong> and <a href="https://example.com">a link</a></p><ul><li>One</li></ul>'))
			.toBe('<p><strong>Bold</strong> and <a href="https://example.com" target="_blank" rel="noopener noreferrer nofollow">a link</a></p><ul><li>One</li></ul>')
	})
})

describe('a comment that is written', () => {
	it('is sent as paragraphs of text: what looks like markup is text', () => {
		expect(asHtml('Hello\n\n<b>there</b> & "you"', people)).toBe('<p>Hello</p><p></p><p>&lt;b&gt;there&lt;/b&gt; &amp; &quot;you&quot;</p>')
		expect(asHtml('  One\r\nTwo  ', people)).toBe('<p>One</p><p>Two</p>')
	})

	it('mentions the people named with an @', () => {
		expect(asHtml('@sam can you look? cc (@robin), @J.Doe.', people)).toBe(
			'<p><mention-user data-id="sam" data-label="Sam Doe"></mention-user> can you look? cc (<mention-user data-id="robin" data-label="robin"></mention-user>),'
			+ ' <mention-user data-id="j.doe" data-label="Jo &quot;J&quot; Doe"></mention-user>.</p>')
	})

	it('leaves an @ that names no one, or is part of a word or an address', () => {
		expect(asHtml('@nobody and @samuel, sam@example.com, a@sam', people)).toBe('<p>@nobody and @samuel, sam@example.com, a@sam</p>')
	})

	it('comes back as it was written', () => {
		for (const text of ['Hello\n\nthere', '@sam can you look? (@robin)', 'a < b & c > d', '<script>alert(1)</script>']) {
			expect(asText(asHtml(text, people))).toBe(text)
		}
	})

	it('keeps the people it mentions already through a change, also one who isn\'t among the people now', () => {
		const was = '<p>Ask <mention-user data-id="alex" data-label="Alex Roe"></mention-user> and <mention-user data-id="sam" data-label="Sam Doe"></mention-user></p>'
		expect(mentionsOf(was)).toEqual([{username: 'alex', name: 'Alex Roe'}, {username: 'sam', name: 'Sam Doe'}])
		// The people haven't loaded: the mentions are sent as they were.
		expect(asHtml(`${asText(was)}!`, mentionsOf(was))).toBe(was.replace('</p>', '!</p>'))
		expect(mentionsOf('<p>No one</p>')).toEqual([])
	})

	it('is not text when it has more than that: changed here, it would lose it', () => {
		expect(asText('<p>Plain<br>lines</p>')).toBe('Plain\nlines')
		// A mention as the server writes it: with the name as text in it.
		expect(asText('<p>Ask <mention-user data-id="sam" data-label="Sam Doe">@Sam Doe</mention-user>.</p>')).toBe('Ask @sam.')
		expect(asText('<p><mention-user data-id="sam"><b>@Sam</b></mention-user></p>')).toBeNull()
		expect(asText('<p><mention-user>@Sam</mention-user></p>')).toBeNull()
		expect(asText('<p>Some <strong>bold</strong></p>')).toBeNull()
		expect(asText('<ul><li>One</li></ul>')).toBeNull()
		expect(asText('<p class="x">Styled</p>')).toBeNull()
		expect(asText('<p><a href="https://example.com">a link</a></p>')).toBeNull()
		expect(asText('Bare text')).toBeNull()
	})
})

describe('a name being written', () => {
	it('is found at the caret, after an @', () => {
		expect(mentionAt('Hi @sa', 6)).toEqual({from: 3, letters: 'sa'})
		expect(mentionAt('@', 1)).toEqual({from: 0, letters: ''})
		expect(mentionAt('Hi @sa and more', 6)).toEqual({from: 3, letters: 'sa'})
		expect(mentionAt('Hi @sam ', 8)).toBeNull()
		expect(mentionAt('sam@exa', 7)).toBeNull()
		expect(mentionAt('Hi', 2)).toBeNull()
	})

	it('offers the people it could be', () => {
		expect(suggested('', people).map(each => each.username)).toEqual(['sam', 'robin', 'j.doe'])
		expect(suggested('D', people).map(each => each.username)).toEqual(['sam', 'j.doe'])
		expect(suggested('ro', people).map(each => each.username)).toEqual(['robin'])
		expect(suggested('x', people)).toEqual([])
	})
})
