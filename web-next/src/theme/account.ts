import {readonly, ref, type Ref, watch} from 'vue'
import {useSession} from '@/auth/session'
import {sayProblem} from '@/client/problem'
import {frontendSettings, useSaveSettings} from '@/client/queries/settings'
import {parseChoice, type ThemeChoice, useTheme} from '@/theme/useTheme'

/** Where the choice is kept on the account: among what the apps keep for themselves, under a key of Cria's own. */
export const THEME_SETTING = 'cria_theme'

/** Why the last choice isn't on the account, when it isn't: for where the theme is chosen to say so. */
const notKept = ref('')

/** What went wrong keeping the last chosen theme with the account; empty when it is kept. */
export function useThemeNotKept(): Readonly<Ref<string>> {
	return readonly(notKept)
}

const same = (a: ThemeChoice, b: ThemeChoice) => a.theme === b.theme && a.mode === b.mode

/** The choice the account has, or null when none was ever made there. */
export function accountTheme(settings: Parameters<typeof frontendSettings>[0]): ThemeChoice | null {
	const kept = frontendSettings(settings)[THEME_SETTING]
	return kept === undefined || kept === null ? null : parseChoice(JSON.stringify(kept))
}

/**
 * Keeps the theme with the person's settings, so that it follows them to
 * another device. For the app as a whole (App.vue).
 * - Signing in: the account's choice is shown, in place of the device's.
 *   An account without one takes the device's the next time it is changed.
 * - Choosing: the choice shows at once and is kept on the device as
 *   before (useTheme), and is saved to the account. If that fails it
 *   stays on the device, and where it was chosen says so (useThemeNotKept).
 */
export function useAccountTheme(): void {
	const {user} = useSession()
	const {choice, show, chosenHere} = useTheme()
	const save = useSaveSettings()

	// Once per person, when who it is becomes known: not with every
	// setting saved after. The account's theme then only changes by a
	// choice made here, which shows already; one that didn't save stays on
	// the device, and a second quick choice isn't undone by the first landing.
	watch(() => user.value?.id, id => {
		// What went wrong for the person before is not this one's to read.
		notKept.value = ''
		const theirs = id === undefined ? null : accountTheme(user.value?.settings)
		if (theirs !== null && !same(theirs, choice.value)) {
			show(theirs)
		}
	}, {immediate: true})

	// Only a choice made in this tab: one that came from another tab is
	// that tab's to save, once, with the settings as it knows them.
	// Always, also when it is what this tab thinks the account has: another
	// device may have changed that since.
	watch(chosenHere, () => {
		if (user.value !== null) {
			notKept.value = ''
			save.mutate({frontend_settings: {[THEME_SETTING]: {...choice.value}}}, {
				onError: error => {
					notKept.value = sayProblem(error, 'The theme couldn\'t be kept with your account. Try again.')
				},
			})
		}
	})
}
