// @vitest-environment jsdom
import DOMPurify from 'dompurify'
import {describe, expect, it} from 'vitest'
import {editable, hasText, safeHtml} from '@/notes/html'

describe('notes that this editor can hold', () => {
	it('are text, lists, links and a checklist', () => {
		expect(editable('<p>Hi <strong>there</strong>, <a href="https://example.com">look</a></p><ul><li><p>one</p></li></ul>')).toBe(true)
		expect(editable('<ul data-type="taskList"><li data-checked="true" data-type="taskItem" data-task-id="ab12"><label><input type="checkbox" checked="checked"><span></span></label><div><p>Milk</p></div></li></ul>')).toBe(true)
		expect(editable('')).toBe(true)
	})

	it('are not ones with something on an element that the editor drops, or that notes shouldn\'t carry', () => {
		// The classic app's mark of a quoted comment.
		expect(editable('<blockquote data-comment-id="12"><p>said</p></blockquote>')).toBe(false)
		// Its extra kinds of link.
		expect(editable('<p><a href="obsidian://open?vault=x">note</a></p>')).toBe(false)
		expect(editable('<p><a href="javascript:alert(1)">x</a></p>')).toBe(false)
		expect(editable('<p><a href="https://example.com/" class="fixed inset-0">x</a></p>')).toBe(false)
		expect(editable('<p id="main">x</p>')).toBe(false)
		expect(editable('<p style="position:fixed">x</p>')).toBe(false)
		expect(editable('<pre><code class="fixed inset-0">x</code></pre>')).toBe(false)
		expect(editable('<ul data-type="taskList"><li data-type="taskItem"><label><input type="image" src="https://example.com/x"><span></span></label><div><p>x</p></div></li></ul>')).toBe(false)
	})

	it('are ones with what the editor writes on its elements', () => {
		expect(editable('<p><a target="_blank" rel="noopener noreferrer nofollow" href="https://example.com/">x</a> <a href="mailto:robin@example.com">y</a></p>')).toBe(true)
		expect(editable('<pre><code class="language-js">x</code></pre><ol start="3"><li><p>three</p></li></ol>')).toBe(true)
	})

	it('are not a table, an image, or a mention', () => {
		expect(editable('<table><tbody><tr><td>1</td></tr></tbody></table>')).toBe(false)
		expect(editable('<p><img src="https://example.com/a.png"></p>')).toBe(false)
		expect(editable('<p><span data-type="mention" data-id="robin">@robin</span></p>')).toBe(false)
		expect(editable('<p>x<sup>2</sup></p>')).toBe(false)
		expect(editable('<div>loose</div>')).toBe(false)
	})
})

describe('whether notes say anything', () => {
	it('is no for what an editor leaves behind', () => {
		expect(hasText('<p></p>')).toBe(false)
		expect(hasText('')).toBe(false)
		expect(hasText(undefined)).toBe(false)
		expect(hasText('<p>x</p>')).toBe(true)
	})
})

describe('notes made safe to show', () => {
	it('keep their text and marks', () => {
		expect(safeHtml('<p>Hi <strong>there</strong></p>')).toBe('<p>Hi <strong>there</strong></p>')
	})

	it('lose scripts and what runs on a click', () => {
		const safe = safeHtml('<p onclick="alert(1)">Hi</p><script>alert(1)</script><a href="javascript:alert(1)">x</a>')
		expect(safe).not.toContain('script')
		expect(safe).not.toContain('onclick')
		expect(safe).not.toContain('javascript:')
	})

	it('load nothing from elsewhere', () => {
		const safe = safeHtml('<p><img src="https://example.com/pixel.png" alt="A chart"><span style="background:url(https://example.com/x)">y</span></p>')
		expect(safe).not.toContain('example.com')
		expect(safe).toContain('[image: A chart]')
	})

	it('load nothing through a field that is an image, or any address but a link\'s', () => {
		const safe = safeHtml('<p>a<input type="image" src="https://example.com/pixel.png"><input src="https://example.com/2"><input type="checkbox" src="https://example.com/3" checked></p>')
		expect(safe).not.toContain('example.com')
		expect(safe).toBe('<p>a<input type="checkbox" checked="" disabled=""></p>')
	})

	it('leave the sanitiser that other code gets as it is', () => {
		safeHtml('<a href="https://example.com/">x</a>')
		expect(DOMPurify.sanitize('<a href="https://example.com/">x</a>')).toBe('<a href="https://example.com/">x</a>')
	})

	it('keep nothing that says how they look or what they are to the app', () => {
		const safe = safeHtml('<a href="https://example.com/" class="fixed inset-0 z-20 bg-surface" id="main" data-task-panel aria-label="Close">x</a><p data-close style="x">y</p>')
		expect(safe).toBe('<a href="https://example.com/" target="_blank" rel="noopener noreferrer nofollow">x</a><p>y</p>')
	})

	it('keep a table and a checklist as they are', () => {
		expect(safeHtml('<table><tbody><tr><td colspan="2">Fern</td></tr></tbody></table>')).toBe('<table><tbody><tr><td colspan="2">Fern</td></tr></tbody></table>')
		expect(safeHtml('<ul data-type="taskList"><li data-checked="true" data-type="taskItem" data-task-id="ab"><label><input type="checkbox" checked="checked"><span></span></label><div><p>Milk</p></div></li></ul>'))
			.toBe('<ul data-type="taskList"><li data-checked="true" data-type="taskItem"><label><input type="checkbox" checked="checked" disabled=""><span></span></label><div><p>Milk</p></div></li></ul>')
	})

	it('open links in a tab of their own', () => {
		expect(safeHtml('<a href="https://example.com/">x</a>')).toContain('target="_blank" rel="noopener noreferrer nofollow"')
	})
})
