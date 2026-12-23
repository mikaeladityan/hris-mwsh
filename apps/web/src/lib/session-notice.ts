// The fixed list that maps the reason code of a refresh 401 to a login notice (SP-BR17, flow.md → What the user sees).
// Isomorphic: no server import. The notice is an enum, never free text, so the URL never carries user or server text (FS04).

export const SESSION_NOTICES = ["idle", "expired", "ended", "password_changed", "security"] as const;
export type SessionNotice = (typeof SESSION_NOTICES)[number];

const NOTICE_BY_CODE: Readonly<Record<string, SessionNotice>> = {
  SESSION_IDLE_EXPIRED: "idle",
  SESSION_ABSOLUTE_EXPIRED: "expired",
  SESSION_REMOTE_ENDED: "ended",
  SESSION_PASSWORD_CHANGED: "password_changed",
  SESSION_REUSE: "security",
  // The session is revoked and the API cannot name the reason. The neutral text is the safest.
  SESSION_ENDED: "expired",
};

export const noticeForSessionCode = (code: unknown): SessionNotice | undefined =>
  typeof code === "string" && Object.hasOwn(NOTICE_BY_CODE, code) ? NOTICE_BY_CODE[code] : undefined;

/** `/login?notice=<enum>` for a reason code, or `undefined` when the code has no notice. */
export const loginPathForSessionCode = (code: unknown): string | undefined => {
  const notice = noticeForSessionCode(code);
  return notice ? `/login?notice=${notice}` : undefined;
};
