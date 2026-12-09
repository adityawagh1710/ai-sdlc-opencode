import notice from '../internal/auth/privacy-notice.json'

/** The privacy notice version; the server records it at sign-up (internal/auth/flows.go embeds the same file). */
export const NOTICE_VERSION: string = notice.version
