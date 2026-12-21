/**
 * The languages the server writes its mails and notifications in: the
 * files of pkg/i18n/lang, by their names there (a test compares the two).
 * The app itself is in English.
 */
export const LANGUAGES = [
	'ar-SA', 'bg-BG', 'ca-ES', 'cs-CZ', 'da-DK', 'de-DE', 'de-swiss', 'el-GR', 'en', 'eo-UY', 'es-ES', 'fa-IR', 'fi-FI',
	'fr-FR', 'he-IL', 'hr-HR', 'hu-HU', 'it-IT', 'ja-JP', 'kn-IN', 'ko-KR', 'lt-LT', 'nl-NL', 'no-NO', 'pl-PL', 'pt-BR',
	'pt-PT', 'ro-RO', 'ru-RU', 'sk-SK', 'sl-SI', 'sr-CS', 'sv-SE', 'th-TH', 'tr-TR', 'uk-UA', 'vi-VN', 'zh-CN', 'zh-TW',
] as const

/** The names the server's files have that aren't a language tag as browsers know them. */
const TAGS: Record<string, string> = {'de-swiss': 'de-CH', 'sr-CS': 'sr', 'eo-UY': 'eo', 'no-NO': 'nb-NO'}

/** A language's name in the language itself ("Deutsch (Deutschland)"), or its code where the browser has no name for it. */
export function languageName(code: string): string {
	try {
		const tag = TAGS[code] ?? code
		const name = new Intl.DisplayNames([tag], {type: 'language'}).of(tag)
		return name && name !== tag ? name.charAt(0).toLocaleUpperCase(tag) + name.slice(1) : code
	} catch {
		return code
	}
}

/** The languages to choose from, by name. */
export function languages(): {code: string, name: string}[] {
	return LANGUAGES.map(code => ({code, name: languageName(code)})).sort((a, b) => a.name.localeCompare(b.name))
}
