/** The shortest password the server takes (its rule for `password` at registration and reset). */
export const PASSWORD_MIN = 8

export const PASSWORD_HINT = `At least ${PASSWORD_MIN} characters.`
export const PASSWORD_TOO_SHORT = `The password needs at least ${PASSWORD_MIN} characters.`
