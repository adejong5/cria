import {computed, type MaybeRefOrGetter, toValue, watch} from 'vue'
import {type QueryClient, useMutation, useQuery, useQueryClient} from '@tanstack/vue-query'
import {criaCalendarEvents, criaGoogleAuthUrl, criaGoogleCalendarsList, criaGoogleCalendarsShow, criaGoogleStatus, criaGoogleUnlink} from '@/client/generated/sdk.gen'
import type {CriaCalendarEvent, CriaCalendarFailed, CriaGoogleCalendar} from '@/client/generated/types.gen'
import {CALENDARS, EVENTS, GOOGLE, weekEventsKey} from '@/client/queries/keys'
import {ApiProblem, sayProblem} from '@/client/problem'
import {type Entry, rangeOf, WEEK_FRESH_FOR} from '@/calendar/week'
import {cssColour} from '@/lists/colours'
import type {Day} from '@/tasks/days'

// The person's Google account, as far as Cria has it: whether one is
// linked, its calendars, which of them the week view shows, and their
// events week by week.

/** A calendar of the linked account. */
export type Calendar = CriaGoogleCalendar & {id: string}

/** A calendar whose events are missing from a week, all or in part, and why. */
export interface Missing {
	/** The calendar's id at Google: two calendars can have one name. */
	id: string
	name: string
	reason: NonNullable<CriaCalendarFailed['reason']>
}

/** A week of the calendars shown. */
export interface WeekEvents {
	entries: Entry[]
	/** The calendars shown, also those with nothing in the week. */
	calendars: Calendar[]
	missing: Missing[]
}

/** How long what was said about the link is taken as it was. What reads through it asks again when it is refused (useLinkChecked). */
const LINK_FRESH_FOR = 60_000

function isCalendar(calendar: CriaGoogleCalendar): calendar is Calendar {
	return typeof calendar.id === 'string' && calendar.id !== ''
}

/** Whether this server can link Google accounts, and whether the person has one linked. */
export function useGoogle() {
	return useQuery({
		queryKey: GOOGLE,
		queryFn: async () => (await criaGoogleStatus()).data,
		// The link is made and ended on its own page, which asks again itself.
		staleTime: LINK_FRESH_FOR,
	})
}

/** What an answer about calendars means that says the link is no good any more: 409. */
export function needsLinkingAgain(error: unknown): boolean {
	return error instanceof ApiProblem && error.status === 409
}

/** Whether the answer says no account is linked: 404. */
export function notLinked(error: unknown): boolean {
	return error instanceof ApiProblem && error.status === 404
}

// The server's codes for what Google did: ErrCodeUnreachable and
// ErrCodeAPIDisabled in pkg/cria/google/errors.go.
const UNREACHABLE = 90023
const API_DISABLED = 90028

/**
 * A sentence for an error of something that goes through Google. What
 * Google did is said as that: it is not this server having a problem,
 * and one of them is for whoever runs the server to put right.
 */
export function sayGoogleProblem(error: unknown, fallback: string): string {
	if (error instanceof ApiProblem && error.code === API_DISABLED) {
		return 'Google refuses this server\'s requests: the Google Calendar API isn\'t enabled for it. Whoever runs this server can enable it in its Google Cloud project.'
	}
	if (error instanceof ApiProblem && error.code === UNREACHABLE) {
		return 'Google couldn\'t be reached, or didn\'t take the request. Try again in a moment.'
	}
	return sayProblem(error, fallback)
}

/** Whether calendars were asked for too often: 429. */
export function askedTooOften(error: unknown): boolean {
	return error instanceof ApiProblem && error.status === 429
}

/**
 * For what reads through the link (the calendars, a week's events): when
 * its answer says the link is gone or no good, the link is asked about
 * again, and says so itself wherever it is shown.
 */
export function useLinkChecked(error: () => unknown): void {
	const queries = useQueryClient()
	watch(error, now => {
		if (needsLinkingAgain(now) || notLinked(now)) {
			void queries.invalidateQueries({queryKey: GOOGLE, exact: true})
		}
	})
}

/** The calendars of the linked account, the account's own first, read from Google now. */
export function useCalendars(wanted: MaybeRefOrGetter<boolean>) {
	return useQuery({
		queryKey: CALENDARS,
		queryFn: async () => ((await criaGoogleCalendarsList()).data ?? []).filter(isCalendar),
		enabled: computed(() => toValue(wanted)),
		// What it says isn't going to change by asking again: the page has a button for that.
		retry: false,
	})
}

/**
 * An address to open, only when it is a web page's over https. Google
 * makes an event's link, and it is put on the page as a link: nothing
 * else than a page is let through (not `javascript:`, not `data:`).
 */
export function webAddress(link: string | undefined): string | undefined {
	try {
		return link && new URL(link).protocol === 'https:' ? link : undefined
	} catch {
		return undefined
	}
}

function entryOf(event: CriaCalendarEvent, calendars: Map<string, Calendar>): Entry | null {
	const start = new Date(event.start ?? '')
	const end = new Date(event.end ?? '')
	if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) {
		return null
	}
	const calendar = calendars.get(event.calendar_id ?? '')
	return {
		// An event's id is its own within its calendar.
		key: `event:${event.calendar_id ?? ''}:${event.id ?? ''}`,
		title: event.title ?? '',
		start,
		end,
		allDay: event.all_day === true,
		colour: cssColour(calendar?.color),
		calendar: calendar?.name,
		location: event.location || undefined,
		task: event.task_id || undefined,
		link: webAddress(event.link),
	}
}

/**
 * The events of the calendars shown, in the week that starts on a day.
 * Each week is asked for by itself and kept: going to a week that was
 * looked at a moment ago asks for nothing.
 */
export function useWeekEvents(week: MaybeRefOrGetter<Day>, zone: MaybeRefOrGetter<string>, wanted: MaybeRefOrGetter<boolean>) {
	return useQuery({
		queryKey: computed(() => weekEventsKey(toValue(week), toValue(zone))),
		queryFn: async ({queryKey: [, , ofWeek, inZone]}): Promise<WeekEvents> => {
			const range = rangeOf(ofWeek, inZone)
			const got = (await criaCalendarEvents({query: {from: range.from.toISOString(), to: range.to.toISOString()}})).data
			const calendars = (got.calendars ?? []).filter(isCalendar)
			const byId = new Map(calendars.map(calendar => [calendar.id, calendar]))
			return {
				entries: (got.events ?? []).flatMap(event => entryOf(event, byId) ?? []),
				calendars,
				missing: (got.failed ?? []).flatMap(failed => failed.reason
					? [{id: failed.calendar_id ?? '', name: byId.get(failed.calendar_id ?? '')?.name || failed.calendar_id || 'A calendar', reason: failed.reason}]
					: []),
			}
		},
		enabled: computed(() => toValue(wanted)),
		staleTime: WEEK_FRESH_FOR,
		// "Link again" and "too often" stay true when asked again at once; the page has a button to try.
		retry: false,
	})
}

// The choices of calendars that are on their way: the last request, and how many were made.
const choosing = new WeakMap<QueryClient, {sending: Promise<unknown>, asked: number}>()

/** Linking, unlinking, and choosing which calendars show. */
export function useGoogleChanges() {
	const queries = useQueryClient()

	/** Everything read through the link is read again. */
	const again = () => queries.invalidateQueries({queryKey: GOOGLE})

	/**
	 * Starts linking: the address of Google's consent screen, to open in
	 * this browser. It ends back here, at `/?google=…`.
	 */
	const link = useMutation({
		mutationFn: async () => {
			const address = (await criaGoogleAuthUrl()).data.url
			if (!address) {
				throw new Error('no address to link at')
			}
			return address
		},
	})

	const unlink = useMutation({
		mutationFn: async () => {
			await criaGoogleUnlink()
		},
		onSuccess: () => {
			// Nothing of its calendars is kept.
			queries.removeQueries({queryKey: CALENDARS})
			queries.removeQueries({queryKey: EVENTS})
		},
		onSettled: again,
	})

	/**
	 * Shows these calendars, by their ids, in place of the ones chosen
	 * before. It shows at once. Choices go to the server one after the
	 * other, so that it ends on the last one made, and only the answer to
	 * that one is shown. It fails when the last choice made was refused,
	 * and the calendars are then read again.
	 */
	async function show(shown: readonly string[]): Promise<void> {
		const turn = choosing.get(queries) ?? {sending: Promise.resolve(), asked: 0}
		choosing.set(queries, turn)
		const mine = ++turn.asked
		const chosen = new Set(shown)
		await queries.cancelQueries({queryKey: CALENDARS, exact: true})
		queries.setQueryData<Calendar[]>(CALENDARS, held => held?.map(calendar => ({...calendar, shown: chosen.has(calendar.id)})))
		const sent = turn.sending.catch(() => undefined).then(() => criaGoogleCalendarsShow({body: {shown: [...chosen]}}))
		turn.sending = sent
		try {
			const calendars = ((await sent).data ?? []).filter(isCalendar)
			if (mine === turn.asked) {
				queries.setQueryData<Calendar[]>(CALENDARS, calendars)
			}
		} catch (error) {
			// A later choice is on its way: that one says how it ends.
			if (mine !== turn.asked) {
				return
			}
			await queries.invalidateQueries({queryKey: CALENDARS, exact: true})
			throw error
		} finally {
			if (mine === turn.asked) {
				// The weeks held are of the calendars chosen before.
				void queries.invalidateQueries({queryKey: EVENTS})
			}
		}
	}

	return {link, unlink, show, again}
}
