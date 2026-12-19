/** The time zones the browser knows, in order: worked out once. UTC is among them whatever the browser lists. */
export const ZONES: readonly string[] = [...new Set(['UTC', ...(typeof Intl.supportedValuesOf === 'function' ? Intl.supportedValuesOf('timeZone') : [])])].sort()
