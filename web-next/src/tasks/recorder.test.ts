import {afterEach, describe, expect, it, vi} from 'vitest'
import {canRecord, MAX_SECONDS, MicRefused, record} from '@/tasks/recorder'

/** Stands in for the browser's microphone and recorder. */
function microphone(options: {supports?: string[], refuses?: DOMException | Error, breaks?: boolean} = {}) {
	const stop = vi.fn()
	const made: Recorder[] = []
	class Recorder {
		static isTypeSupported = (kind: string) => (options.supports ?? ['audio/webm']).includes(kind)
		state = 'inactive'
		mimeType: string
		ondataavailable: ((event: {data: Blob}) => void) | null = null
		onstop: (() => void) | null = null
		constructor(_stream: unknown, public asked?: {mimeType?: string}) {
			if (options.breaks) {
				throw new Error('no recorder')
			}
			this.mimeType = asked?.mimeType ?? ''
			made.push(this)
		}
		start() {
			this.state = 'recording'
		}
		stop() {
			this.state = 'inactive'
			this.ondataavailable?.({data: new Blob(['one'])})
			this.ondataavailable?.({data: new Blob([])})
			this.ondataavailable?.({data: new Blob(['two'])})
			this.onstop?.()
		}
	}
	vi.stubGlobal('MediaRecorder', Recorder)
	vi.stubGlobal('navigator', {mediaDevices: {
		getUserMedia: options.refuses ? () => Promise.reject(options.refuses) : () => Promise.resolve({getTracks: () => [{stop}]}),
	}})
	return {stop, made}
}

afterEach(() => {
	vi.unstubAllGlobals()
	vi.useRealTimers()
})

describe('recording a clip', () => {
	it('can only where the browser has a recorder and a microphone to ask for', () => {
		expect(canRecord()).toBe(false)
		microphone()
		expect(canRecord()).toBe(true)
		vi.stubGlobal('navigator', {})
		expect(canRecord()).toBe(false)
	})

	it('gives the clip, of the first kind the browser makes, and lets the microphone go', async () => {
		const {stop, made} = microphone({supports: ['audio/mp4', 'audio/ogg;codecs=opus']})
		const recording = await record(() => {})
		expect(made[0]?.asked).toEqual({mimeType: 'audio/mp4'})
		expect(stop).not.toHaveBeenCalled()
		const clip = await recording.stop()
		expect(clip.type).toBe('audio/mp4')
		expect(await clip.text()).toBe('onetwo')
		expect(stop).toHaveBeenCalledOnce()
	})

	it('takes what the browser makes where it names none of the kinds', async () => {
		const {made} = microphone({supports: []})
		const recording = await record(() => {})
		expect(made[0]?.asked).toBeUndefined()
		expect((await recording.stop()).type).toBe('audio/webm')
	})

	it('says when a clip is as long as one may be, and not after it ended', async () => {
		vi.useFakeTimers()
		microphone()
		const full = vi.fn()
		await record(full)
		vi.advanceTimersByTime(MAX_SECONDS * 1000 - 1)
		expect(full).not.toHaveBeenCalled()
		vi.advanceTimersByTime(1)
		expect(full).toHaveBeenCalledOnce()

		const ended = vi.fn()
		await (await record(ended)).stop()
		vi.advanceTimersByTime(MAX_SECONDS * 1000)
		expect(ended).not.toHaveBeenCalled()
	})

	it('gives what there was of a clip that ended by itself, and doesn\'t wait for an end that came already', async () => {
		const {stop, made} = microphone()
		const over = vi.fn()
		const recording = await record(over)
		// The microphone was unplugged: the browser ends the recording, and who asked for it is told.
		made[0]?.stop()
		expect(stop).toHaveBeenCalledOnce()
		expect(over).toHaveBeenCalledOnce()
		const clip = await recording.stop()
		expect(await clip.text()).toBe('onetwo')
		expect(over).toHaveBeenCalledOnce()
	})

	it('doesn\'t say a clip is over that was ended, or thrown away, by who asked for it', async () => {
		microphone()
		const over = vi.fn()
		await (await record(over)).stop();
		(await record(over)).cancel()
		expect(over).not.toHaveBeenCalled()
	})

	it('throws the clip away when it is cancelled, and lets the microphone go', async () => {
		const {stop, made} = microphone()
		const recording = await record(() => {})
		recording.cancel()
		expect(made[0]?.state).toBe('inactive')
		expect(stop).toHaveBeenCalledOnce()
	})

	it('tells a refusal from another failure, and lets the microphone go when no recorder can be made', async () => {
		microphone({refuses: new DOMException('no', 'NotAllowedError')})
		await expect(record(() => {})).rejects.toBeInstanceOf(MicRefused)
		microphone({refuses: new DOMException('none', 'NotFoundError')})
		await expect(record(() => {})).rejects.toMatchObject({name: 'NotFoundError'})
		const {stop} = microphone({breaks: true})
		await expect(record(() => {})).rejects.toThrow('no recorder')
		expect(stop).toHaveBeenCalledOnce()
	})
})
