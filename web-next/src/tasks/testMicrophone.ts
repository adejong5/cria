import {type Mock, vi} from 'vitest'

/** The recorders made since the microphone was last stood in for. */
export const made: {stop(): void}[] = []

/** Stands in for the browser's microphone and recorder. `refused` is the person saying no, `silent` a clip with nothing in it. Returns what stops the microphone's track. */
export function microphone(refused = false, silent = false): Mock {
	const tracks = [{stop: vi.fn()}]
	made.length = 0
	class Recorder {
		static isTypeSupported = (kind: string) => kind === 'audio/webm;codecs=opus'
		state = 'inactive'
		mimeType: string
		ondataavailable: ((event: {data: Blob}) => void) | null = null
		onstop: (() => void) | null = null
		constructor(_stream: unknown, options?: {mimeType?: string}) {
			this.mimeType = options?.mimeType ?? ''
			made.push(this)
		}
		start() {
			this.state = 'recording'
		}
		stop() {
			this.state = 'inactive'
			this.ondataavailable?.({data: new Blob(silent ? [] : ['some audio'], {type: this.mimeType})})
			this.onstop?.()
		}
	}
	vi.stubGlobal('MediaRecorder', Recorder)
	vi.stubGlobal('navigator', {
		...navigator,
		mediaDevices: {
			getUserMedia: refused
				? () => Promise.reject(new DOMException('no', 'NotAllowedError'))
				: () => Promise.resolve({getTracks: () => tracks}),
		},
	})
	return tracks[0]!.stop
}
