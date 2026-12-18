import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, mount} from '@vue/test-utils'
import {h} from 'vue'
import {setupClient} from '@/client/http'
import {json, problem} from '@/client/testAnswers'
import {resetSession, startSession} from '@/auth/session'
import {makeToken} from '@/auth/testToken'
import {TOKEN_KEY} from '@/auth/token'
import PersonGate from '@/components/PersonGate.vue'

enableAutoUnmount(afterEach)

/** A server that answers who is signed in when `answer` is called, or fails while `down` is true. */
function server() {
	const state = {down: false, asked: 0, answer: () => undefined as void}
	vi.stubGlobal('fetch', vi.fn(async () => {
		state.asked++
		if (state.down) {
			return problem(500, 'Internal server error')
		}
		await new Promise<void>(resolve => {
			state.answer = resolve
		})
		return json({id: 1, username: 'robin', settings: {timezone: 'UTC'}})
	}))
	return state
}

function gate(needed = true) {
	return mount(PersonGate, {props: {needed}, slots: {default: () => h('p', {id: 'screen'}, 'The screen')}})
}

beforeEach(() => {
	localStorage.clear()
	resetSession()
	setupClient()
	localStorage.setItem(TOKEN_KEY, makeToken({exp: Math.floor(Date.now() / 1000) + 600}))
})

afterEach(() => vi.unstubAllGlobals())

describe('PersonGate', () => {
	it('holds the screen back until the account is loaded', async () => {
		const state = server()
		await startSession()
		const wrapper = gate()
		// The server has been asked who it is, and hasn't answered yet.
		await flushPromises()
		expect(state.asked).toBe(1)
		expect(wrapper.find('#screen').exists()).toBe(false)
		expect(wrapper.find('[role="status"]').text()).toBe('Loading…')

		state.answer()
		await flushPromises()
		expect(wrapper.find('#screen').exists()).toBe(true)
		expect(wrapper.find('[role="status"]').exists()).toBe(false)
	})

	it('shows a screen that doesn\'t need the account at once', async () => {
		server()
		await startSession()
		expect(gate(false).find('#screen').exists()).toBe(true)
	})

	it('says so when the account can\'t be loaded, and tries again when asked', async () => {
		const state = server()
		state.down = true
		await startSession()
		await flushPromises()
		const wrapper = gate()
		expect(wrapper.find('[role="alert"]').text()).toBe('Your account couldn\'t be loaded. Check your connection and try again.')
		expect(wrapper.find('#screen').exists()).toBe(false)

		// Still down: the same again, having asked once more.
		const before = state.asked
		await wrapper.find('button').trigger('click')
		await flushPromises()
		expect(state.asked).toBe(before + 1)
		expect(wrapper.find('[role="alert"]').exists()).toBe(true)

		state.down = false
		await wrapper.find('button').trigger('click')
		await flushPromises()
		state.answer()
		await flushPromises()
		expect(wrapper.find('#screen').exists()).toBe(true)
	})
})
