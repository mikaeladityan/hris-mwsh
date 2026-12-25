import { useCallback, useEffect, useRef, useState } from 'react'
import { onlineManager, useMutation, useQueryClient, type QueryKey } from '@tanstack/react-query'
import { ApiClientError, ApiOutcomeUnknownError, apiErrorCode } from '@/lib/api-error'
import { classifyMutationOutcome } from '@/lib/mutation-outcome'
import { refetchQueryTargetsFresh } from '@/lib/query-refresh'
import { useCommandKey } from '@/hooks/use-command-key'
import type { CommandAttemptSlot, CommandSlotAttempt } from '@/hooks/use-command-attempt-slot'

export type CommandOutcomeStatus = 'idle' | 'saving' | 'success' | 'failure' | 'uncertain' | 'refresh-failed'

type KeyGetter = readonly QueryKey[] | (() => readonly QueryKey[])

interface UseCommandOutcomeOptions<TPayload, TResponse, TIdentity, TTarget> {
  execute: (payload: TPayload, key: string, isCurrent: () => boolean, target: TTarget) => Promise<TResponse>
  readIdentity: () => TIdentity
  /** The attempt slot of the page. Every change of the attempt is a compare-and-set on its key. */
  slot: CommandAttemptSlot<TPayload, TIdentity, TTarget>
  /** What a new attempt of this hook is for (a settings change, a role, ...). The slot stores it with the attempt. */
  target: TTarget
  /** Whether the attempt in the slot belongs to this hook. Defaults to every attempt. */
  ownsAttempt?: (attempt: CommandSlotAttempt<TPayload, TIdentity, TTarget>) => boolean
  postReplayCodes?: readonly string[] | ((payload: TPayload) => readonly string[])
  releaseCodes?: readonly string[]
  /** Explicit: the key follows this identity of the payload, not the whole payload (see `useCommandKey`). Attendance punch only. */
  keyIdentity?: (payload: TPayload) => unknown
  /** The reads a confirmed commit refreshes. */
  refreshQueryKeys?: KeyGetter
  /** The reads "Periksa Data" checks. Defaults to the refresh targets. */
  checkQueryKeys?: KeyGetter
  onRefreshResult?: (fresh: boolean) => void
  onCommit?: () => void
}

interface MutationVariables<TPayload, TIdentity, TTarget> {
  payload: TPayload
  identity: TIdentity
  /** The key the slot was claimed with: the only key this send may use. */
  key: string
  replay?: CommandSlotAttempt<TPayload, TIdentity, TTarget>
  /** Called right before the request goes out: from here on the command may have been committed. */
  onSend: () => void
}

function identityError(): ApiOutcomeUnknownError {
  return new ApiOutcomeUnknownError('identity', new Error('The command identity changed before the send.'))
}

/** An offline device sends nothing. The attempt keeps its key and payload and waits for a tap on Kirim Ulang (BR31, AC42). */
function assertOnline(): void {
  if (!onlineManager.isOnline()) throw new ApiOutcomeUnknownError('network', new Error('The device is offline.'))
}

const resolveKeys =(keys: KeyGetter | undefined): readonly QueryKey[] =>
  typeof keys === 'function' ? keys() : keys ?? []

const isAccessError = (error: unknown): boolean =>
  (error instanceof ApiClientError && [401, 403, 404].includes(error.status)) ||
  (error instanceof ApiOutcomeUnknownError && error.reason === 'identity')

export type CommandOutcomeResult<TResponse> =
  | { sent: true; response: TResponse }
  | { sent: false; reason: 'blocked' | 'identity-changed' }

/**
 * Keep write outcome separate from refresh state. The page owns the command attempt in a slot: the hook claims it by
 * key before it queues the send, and writes each result to it by key, so a hook that mounts later reads the same state
 * and a late answer of an old session cannot change another attempt.
 */
export function useCommandOutcome<TPayload, TResponse, TIdentity, TTarget>(
  options: UseCommandOutcomeOptions<TPayload, TResponse, TIdentity, TTarget>,
) {
  type Attempt = CommandSlotAttempt<TPayload, TIdentity, TTarget>
  const queryClient = useQueryClient()
  const commandKey = useCommandKey(options.releaseCodes, options.keyIdentity as ((payload: unknown) => unknown) | undefined)
  const inFlight = useRef(false)
  const [status, setStatusState] = useState<CommandOutcomeStatus>('idle')
  const [error, setError] = useState<unknown>(null)
  const [reloadError, setReloadError] = useState<unknown>(null)
  const readIdentityRef = useRef(options.readIdentity)
  readIdentityRef.current = options.readIdentity
  const currentIdentity = readIdentityRef.current()
  const optionsRef = useRef(options)
  optionsRef.current = options
  // The slot callbacks read a ref, so the slot of an earlier render is as current as the latest one.
  const slot = options.slot

  // The lock lives in refs, so a `submit` or `resend` captured in an earlier render sees the same state as a new one.
  const statusRef = useRef<CommandOutcomeStatus>('idle')
  const setStatus = useCallback((next: CommandOutcomeStatus) => {
    statusRef.current = next
    setStatusState(next)
  }, [])
  const owns = (attempt: Attempt | null): attempt is Attempt =>
    attempt !== null && (optionsRef.current.ownsAttempt?.(attempt) ?? true)

  const mutation = useMutation<
    TResponse,
    ApiClientError | ApiOutcomeUnknownError,
    MutationVariables<TPayload, TIdentity, TTarget>
  >({
    mutationFn: async ({ payload, identity, key, replay, onSend }) => {
      if (!Object.is(readIdentityRef.current(), identity)) throw identityError()
      // The send may leave only while the slot still holds this command in the phase 'sending'. A send that waited
      // offline while the identity went A, B, A finds an empty slot and sends nothing (never a key the slot does not hold).
      const held = slot.get()
      if (held === null || held.key !== key || held.phase !== 'sending') throw identityError()

      if (replay) {
        onSend()
        assertOnline()
        return options.execute(replay.payload, key, () => Object.is(readIdentityRef.current(), replay.identity), replay.target)
      }

      return commandKey.send(payload, (sendKey) => {
        // The key layer must give back the claimed key: no new key is ever computed here.
        if (sendKey !== key) throw identityError()
        onSend()
        assertOnline()
        return options.execute(payload, key, () => Object.is(readIdentityRef.current(), identity), held.target)
      })
    },
    retry: 0,
    // 'always': the mutation never pauses. A paused send would leave by itself when the network returns, with the time
    // of the return (BR31). Offline, `assertOnline` ends the attempt as uncertain; only Kirim Ulang sends it again.
    networkMode: 'always',
  })

  const refreshKeys = useCallback(async (keys: KeyGetter | undefined): Promise<boolean> => {
    try {
      return await refetchQueryTargetsFresh(queryClient, resolveKeys(keys))
    } catch {
      return false
    }
  }, [queryClient])

  // A confirmed save is never undone by what follows it: a failing commit hook or target selection is a refresh failure.
  const afterCommit = useCallback(() => {
    const current = optionsRef.current
    let fresh: Promise<boolean>
    try {
      current.onCommit?.()
      fresh = refreshKeys(current.refreshQueryKeys)
    } catch {
      fresh = Promise.resolve(false)
    }
    void fresh.then((isFresh) => {
      try {
        current.onRefreshResult?.(isFresh)
      } finally {
        if (!isFresh) setStatus('refresh-failed')
      }
    })
  }, [refreshKeys, setStatus])

  const held = slot.attempt
  const owned = owns(held) ? held : null
  const ownedKey = owned?.key
  const ownedIdentity = owned?.identity

  // A change of the session identity drops the attempt: its key and payload belong to the identity that started it.
  useEffect(() => {
    if (ownedKey === undefined || Object.is(currentIdentity, ownedIdentity)) return

    slot.release(ownedKey)
    commandKey.reset()
    setError(identityError())
    setStatus('uncertain')
  }, [commandKey.reset, currentIdentity, ownedIdentity, ownedKey, setStatus, slot.release])

  const codesFor = (payload: TPayload): readonly string[] => {
    const codes = optionsRef.current.postReplayCodes
    return typeof codes === 'function' ? codes(payload) : codes ?? []
  }

  const submit = useCallback(async (payload: TPayload): Promise<CommandOutcomeResult<TResponse>> => {
    if (inFlight.current || statusRef.current === 'uncertain' || slot.get() !== null) return { sent: false, reason: 'blocked' }

    // The key comes from the payload at once and the slot is claimed before the send is queued: a send that waits
    // offline already holds the lock, and a hook that mounts meanwhile cannot queue the same payload with another key.
    const identity = readIdentityRef.current()
    const key = commandKey.keyFor(payload)
    const claimed = slot.claim({ key, payload, identity, target: optionsRef.current.target, postReplayCodes: [...codesFor(payload)] })
    if (!claimed) return { sent: false, reason: 'blocked' }

    inFlight.current = true
    setError(null)
    setReloadError(null)
    setStatus('saving')
    let started = false
    let response: TResponse

    try {
      response = await mutation.mutateAsync({ payload, identity, key, onSend: () => { started = true } })
    } catch (caught: unknown) {
      setError(caught)
      if (caught instanceof ApiOutcomeUnknownError && caught.reason === 'identity') {
        // The session changed. A send that already left may have committed, so it stays uncertain without a resend;
        // a check that stopped the send is a plain failure: nothing went out.
        slot.release(key)
        commandKey.reset()
        setStatus(started ? 'uncertain' : 'failure')
      } else if (started && classifyMutationOutcome(caught) === 'uncertain') {
        // The lock is set before the in-flight flag clears.
        setStatus('uncertain')
        slot.markUncertain(key, caught)
      } else if (started) {
        // A confirmed failure of the first send stays in the slot with its key until the mounted sheet shows it.
        setStatus('failure')
        slot.recordFirstSendFailure(key, caught)
      } else {
        commandKey.reset()
        slot.release(key)
        setStatus('failure')
      }
      inFlight.current = false
      throw caught
    }

    commandKey.reset()
    slot.release(key, true)
    setStatus('success')
    inFlight.current = false
    afterCommit()
    return { sent: true, response }
  }, [afterCommit, commandKey.keyFor, commandKey.reset, mutation.mutateAsync, setStatus, slot.claim, slot.get, slot.markUncertain, slot.recordFirstSendFailure, slot.release])

  const resend = useCallback(async (): Promise<CommandOutcomeResult<TResponse>> => {
    const attempt = slot.get()
    if (!owns(attempt) || inFlight.current || attempt.phase !== 'uncertain' || attempt.result?.kind === 'blocked') {
      return { sent: false, reason: 'blocked' }
    }
    const key = attempt.key

    if (!Object.is(readIdentityRef.current(), attempt.identity)) {
      slot.release(key)
      commandKey.reset()
      setError(identityError())
      setStatus('uncertain')
      return { sent: false, reason: 'identity-changed' }
    }
    if (!slot.markSending(key)) return { sent: false, reason: 'blocked' }

    inFlight.current = true
    setError(null)
    setReloadError(null)
    setStatus('saving')
    let response: TResponse

    try {
      response = await mutation.mutateAsync({ payload: attempt.payload, identity: attempt.identity, key, replay: attempt, onSend: () => undefined })
    } catch (caught: unknown) {
      setError(caught)
      if (caught instanceof ApiOutcomeUnknownError && caught.reason === 'identity') {
        slot.release(key)
        commandKey.reset()
        setStatus('uncertain')
      } else if (caught instanceof ApiClientError && attempt.postReplayCodes.includes(apiErrorCode(caught) ?? '')) {
        // The rejection stays in the slot until the sheet that is mounted has shown it (`acknowledge`).
        setStatus('failure')
        slot.recordResendRejection(key, caught)
      } else if (isAccessError(caught)) {
        setStatus('uncertain')
        slot.block(key, 'access', caught)
      } else {
        setStatus('uncertain')
        if (caught instanceof ApiClientError) slot.recordResendRejection(key, caught)
        else slot.markUncertain(key, caught)
      }
      inFlight.current = false
      throw caught
    }

    slot.release(key, true)
    commandKey.reset()
    setStatus('success')
    inFlight.current = false
    afterCommit()
    return { sent: true, response }
  }, [afterCommit, commandKey.reset, mutation.mutateAsync, setStatus, slot.block, slot.get, slot.markSending, slot.markUncertain, slot.recordResendRejection, slot.release])

  // "Periksa Data" reads its own targets and never reports to the page as a saved refresh.
  const checkData = useCallback(async (): Promise<boolean> => {
    const keys = optionsRef.current.checkQueryKeys ?? optionsRef.current.refreshQueryKeys
    const fresh = await refreshKeys(keys)
    setReloadError(fresh ? null : new Error('Data terbaru gagal dimuat. Coba lagi.'))
    if (fresh && statusRef.current === 'refresh-failed') setStatus('success')
    return fresh
  }, [refreshKeys, setStatus])

  // A send that is running cannot be discarded: its key and payload stay until the answer arrives.
  const discard = useCallback((): boolean => {
    const attempt = slot.get()
    if (inFlight.current || (owns(attempt) && attempt.phase === 'sending')) return false
    if (owns(attempt)) slot.release(attempt.key)
    commandKey.reset()
    setError(null)
    setReloadError(null)
    setStatus('idle')
    return true
  }, [commandKey.reset, setStatus, slot.get, slot.release])

  const result = owned?.result ?? null
  // A resend answered with a listed post-replay code: the sheet that is mounted shows it, then acknowledges it.
  const postReplayRejection =
    owned !== null && result?.kind === 'rejected' && result.error instanceof ApiClientError &&
    owned.postReplayCodes.includes(apiErrorCode(result.error) ?? '')
      ? { key: owned.key, error: result.error, attempt: owned }
      : null

  // The first send was rejected for sure: the sheet that is mounted maps the failure to its fields, then acknowledges it.
  const firstSendFailure =
    owned !== null && result?.kind === 'failed' && result.error instanceof ApiClientError
      ? { key: owned.key, error: result.error, attempt: owned }
      : null

  // The sheet has shown the rejection it was given. The slot is released only when it still holds that key and its stored
  // result is a confirmed failure (a listed post-replay code, or the first send rejected for sure). A stale key, a 429 or
  // any other rejection never releases it.
  const acknowledge = useCallback((key: string): boolean => {
    const attempt = slot.get()
    if (!owns(attempt) || attempt.key !== key) return false
    const stored = attempt.result
    const listed = stored?.kind === 'rejected' && stored.error instanceof ApiClientError &&
      attempt.postReplayCodes.includes(apiErrorCode(stored.error) ?? '')
    if (!listed && stored?.kind !== 'failed') return false
    // A rejected first send keeps its key for an unchanged retry (BR11). The key layer of this hook may be a new one
    // (a restored sheet), so it takes the key and payload over before the slot lets them go.
    if (!listed) commandKey.adopt(attempt.key, attempt.payload, stored?.error)
    if (!slot.release(key)) return false
    // A resend rejection ends the command.
    if (listed) commandKey.reset()
    setError(null)
    setStatus('failure')
    return true
  }, [commandKey.adopt, commandKey.reset, setStatus, slot.get, slot.release])

  const shownError = result?.error ?? error
  const accessError = result?.kind === 'blocked' || isAccessError(shownError)
  const identityMatches = owned !== null && Object.is(currentIdentity, owned.identity)
  const sending = status === 'saving' || owned?.phase === 'sending'

  return {
    status: sending ? 'saving' as const : owned?.phase === 'failed' ? 'failure' as const : owned ? 'uncertain' as const : status,
    error: shownError,
    reloadError,
    isSaving: sending,
    attempt: owned,
    postReplayRejection,
    firstSendFailure,
    // A resend that runs now still shows the uncertain state; a first send that runs on another mount does not.
    resending: owned?.phase === 'sending' && owned.replay,
    canResend: Boolean(owned && owned.phase !== 'failed' && identityMatches && !accessError && postReplayRejection === null && (owned.phase === 'uncertain' || owned.replay)),
    submit,
    resend,
    checkData,
    discard,
    acknowledge,
  }
}
