import {describe, expect, it} from 'vitest'
import {createMemoryHistory, createRouter} from 'vue-router'
import {routes} from '@/router/routes'

describe('the addresses of screens there were', () => {
	const leadsTo = (path: string) => createRouter({history: createMemoryHistory(), routes}).resolve(path)

	it('lead to what has taken their place', () => {
		// What is due on the days ahead is in the calendar.
		expect(leadsTo('/upcoming').matched[0]?.redirect).toEqual({name: 'calendar'})
		// A question is asked from every screen.
		expect(leadsTo('/ask').matched[0]?.redirect).toEqual({name: 'today'})
	})
})
