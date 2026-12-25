/**
 * What just happened on the way to a sign-in page, as the `notice` of its
 * address says: the same on the page with the form and on the Android
 * app's, which has none. Empty for anything else.
 */
export function signInNotice(notice: unknown): string {
	switch (notice) {
		case 'password-set':
			return 'Your password is changed. Sign in with the new one.'
		case 'email-confirmed':
			return 'Your email address is confirmed. You can sign in now.'
		case 'signed-out':
			return 'You are signed out.'
		case 'codes-on':
			return 'Two-factor codes are on. Sign in again; you will be asked for a code.'
		default:
			return ''
	}
}
