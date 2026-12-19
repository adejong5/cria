import {describe, expect, it} from 'vitest'
import {isPicture, limitBytes, saySize, sayTooLarge} from '@/attachments/size'

describe('the server\'s limit for a file', () => {
	it('is read from its own words, in megabytes of 1024 × 1024 bytes', () => {
		expect(limitBytes('20MB')).toBe(20 * 1024 * 1024)
		expect(limitBytes('1GB')).toBe(1024 * 1024 * 1024)
		expect(limitBytes(' 5 mb ')).toBe(5 * 1024 * 1024)
		expect(limitBytes('2048KB')).toBe(2 * 1024 * 1024)
	})

	it('is whole megabytes, and the server\'s default where that comes to none', () => {
		expect(limitBytes('1536KB')).toBe(1024 * 1024)
		expect(limitBytes('500KB')).toBe(20 * 1024 * 1024)
	})

	it('is not known when the words can\'t be read', () => {
		expect(limitBytes(undefined)).toBeNull()
		expect(limitBytes('')).toBeNull()
		expect(limitBytes('plenty')).toBeNull()
		expect(limitBytes('20 parsecs')).toBeNull()
	})
})

describe('a size', () => {
	it('is said in the unit it is read best in', () => {
		expect(saySize(5)).toBe('5 B')
		expect(saySize(1024)).toBe('1 KB')
		expect(saySize(348_160)).toBe('340 KB')
		expect(saySize(1_258_291)).toBe('1.2 MB')
		expect(saySize(20 * 1024 * 1024)).toBe('20 MB')
		expect(saySize(21_000_000)).toBe('20 MB')
		expect(saySize(3 * 1024 * 1024 * 1024)).toBe('3 GB')
	})
})

describe('a picture', () => {
	it('is told by its kind', () => {
		expect(isPicture('image/png')).toBe(true)
		expect(isPicture('IMAGE/JPEG')).toBe(true)
		expect(isPicture('text/plain; charset=utf-8')).toBe(false)
		expect(isPicture(undefined)).toBe(false)
	})
})

describe('a file over the limit', () => {
	const MB = 1024 * 1024

	it('is said with its size and the limit', () => {
		expect(sayTooLarge('film.mov', 3 * MB, MB)).toBe('film.mov is too large: 3 MB. A file can be up to 1 MB.')
	})

	it('is a little over a limit its size reads the same as', () => {
		expect(sayTooLarge('film.mov', MB + 1, MB)).toBe('film.mov is too large: a little over 1 MB. A file can be up to 1 MB.')
	})

	it('is said without a limit where the server\'s isn\'t known', () => {
		expect(sayTooLarge('film.mov', 3 * MB, null)).toBe('film.mov is 3 MB, which is more than this server takes.')
	})
})
