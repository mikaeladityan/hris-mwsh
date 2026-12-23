import { useCallback, useRef } from 'react'
import { ApiClientError, apiErrorCode } from '@/lib/api-error'

const DEFAULT_RELEASE_CODES = ['IDEMPOTENCY_CONFLICT'] as const

const isReleaseAnswer = (error: unknown, releaseCodes: readonly string[]): boolean =>
  error instanceof ApiClientError && error.status === 409 && releaseCodes.includes(apiErrorCode(error) ?? '')

/**
 * Keep one idempotency key per payload until success or a command-specific release code.
 *
 * `keyIdentity` is an explicit option for a command whose retry may add a field without becoming another command: the key
 * follows `keyIdentity(payload)` instead of the whole payload. Use it only where the API proves that the first send stored
 * nothing (the attendance punch with `NOTE_REQUIRED`, AC68). No other command may widen its key this way.
 */
export function useCommandKey(
  releaseCodes: readonly string[] = DEFAULT_RELEASE_CODES,
  keyIdentity?: (payload: unknown) => unknown,
) {
  const active = useRef<{ key: string; payload: string } | null>(null)
  // The latest function, so a caller may pass an inline one.
  const identityRef = useRef(keyIdentity)
  identityRef.current = keyIdentity
  const identityOf = useCallback((payload: unknown): string => JSON.stringify(identityRef.current ? identityRef.current(payload) : payload), [])

  const keyFor = useCallback((payload: unknown): string => {
    const serialized = identityOf(payload)
    if (active.current === null || active.current.payload !== serialized) {
      active.current = { key: crypto.randomUUID(), payload: serialized }
    }
    return active.current.key
  }, [identityOf])

  const release = useCallback((key: string) => {
    if (active.current?.key === key) active.current = null
  }, [])

  const reset = useCallback(() => {
    active.current = null
  }, [])

  /**
   * Takes over the key and payload of a command another instance of this hook sent and lost (a restored sheet).
   * An identical payload then reuses the key; a changed payload gets a new one. An answer with a release code ends the
   * key, so it is never taken over.
   */
  const adopt = useCallback(
    (key: string, payload: unknown, answer?: unknown) => {
      if (isReleaseAnswer(answer, releaseCodes)) return;
      active.current = { key, payload: identityOf(payload) };
    },
    [identityOf, releaseCodes],
  )

  const send = useCallback(
    async <T,>(payload: unknown, run: (key: string) => Promise<T>): Promise<T> => {
      const key = keyFor(payload)
      try {
        const result = await run(key)
        release(key)
        return result
      } catch (error) {
        if (isReleaseAnswer(error, releaseCodes)) release(key)
        throw error
      }
    },
    [keyFor, release, releaseCodes],
  )

  return { send, reset, keyFor, adopt }
}
