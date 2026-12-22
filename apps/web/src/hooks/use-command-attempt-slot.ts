import { useCallback, useMemo, useRef, useState } from 'react'

/** What the last answer of a resend says. The slot keeps it so any sheet that is mounted now can show it. */
export type CommandAttemptResult =
  /** The send ended without an answer. */
  | { kind: 'uncertain'; error: unknown }
  /** A resend was rejected; the caller decides whether the rejection unlocks the form (a listed post-replay code). */
  | { kind: 'rejected'; error: unknown }
  /** No resend may follow: the access ended or the session changed. */
  | { kind: 'blocked'; reason: 'access' | 'identity'; error: unknown }
  /** The first send was answered with a confirmed failure. The slot keeps it until a sheet has shown it. */
  | { kind: 'failed'; error: unknown }

/** The one command a page keeps from the moment its send starts. `key` names it in every transition. */
export interface CommandSlotAttempt<TPayload, TIdentity, TTarget> {
  key: string
  payload: TPayload
  identity: TIdentity
  target: TTarget
  postReplayCodes: readonly string[]
  /**
   * 'sending': a request is running or queued. 'uncertain': its answer was lost, a resend may follow.
   * 'failed': the first send was rejected for sure; the slot waits for a sheet to show the failure.
   */
  phase: 'sending' | 'uncertain' | 'failed'
  /** True once the answer of a send was lost: a send that runs now is a resend of the same key and payload. */
  replay: boolean
  result: CommandAttemptResult | null
}

export interface CommandSlotState<TPayload, TIdentity, TTarget> {
  attempt: CommandSlotAttempt<TPayload, TIdentity, TTarget> | null
  /** The key of the last attempt a confirmed success released. A restored sheet closes on it. */
  committedKey: string | null
}

export type CommandSlotAction<TPayload, TIdentity, TTarget> =
  | { type: 'claim'; attempt: CommandSlotAttempt<TPayload, TIdentity, TTarget> }
  | { type: 'sending'; key: string }
  | { type: 'uncertain'; key: string; error: unknown }
  | { type: 'rejection'; key: string; error: unknown }
  | { type: 'failure'; key: string; error: unknown }
  | { type: 'block'; key: string; reason: 'access' | 'identity'; error: unknown }
  | { type: 'release'; key: string; committed: boolean }

/**
 * Every transition is a compare-and-set on the attempt key: it applies only while the slot still holds that key, and it
 * returns the same state object when it does not. A late answer of an old session, another record or an unmounted sheet
 * therefore never changes or clears another attempt.
 */
export function commandSlotReducer<TPayload, TIdentity, TTarget>(
  state: CommandSlotState<TPayload, TIdentity, TTarget>,
  action: CommandSlotAction<TPayload, TIdentity, TTarget>,
): CommandSlotState<TPayload, TIdentity, TTarget> {
  const held = state.attempt
  if (action.type === 'claim') {
    // The slot takes an attempt only when it is empty. The same key is already held: nothing changes.
    if (held === null) return { ...state, attempt: { ...action.attempt, phase: 'sending', replay: false, result: null } }
    return state
  }
  if (held === null || held.key !== action.key) return state

  switch (action.type) {
    case 'sending':
      // A resend starts only from an uncertain attempt that no block stops.
      if (held.phase !== 'uncertain' || held.result?.kind === 'blocked') return state
      return { ...state, attempt: { ...held, phase: 'sending', replay: true, result: null } }
    case 'uncertain':
      if (held.phase !== 'sending') return state
      return { ...state, attempt: { ...held, phase: 'uncertain', replay: true, result: { kind: 'uncertain', error: action.error } } }
    case 'rejection':
      if (held.phase !== 'sending') return state
      return { ...state, attempt: { ...held, phase: 'uncertain', replay: true, result: { kind: 'rejected', error: action.error } } }
    case 'failure':
      if (held.phase !== 'sending' || held.replay) return state
      return { ...state, attempt: { ...held, phase: 'failed', result: { kind: 'failed', error: action.error } } }
    case 'block':
      return { ...state, attempt: { ...held, phase: 'uncertain', replay: true, result: { kind: 'blocked', reason: action.reason, error: action.error } } }
    case 'release':
      return { attempt: null, committedKey: action.committed ? action.key : state.committedKey }
  }
}

export interface CommandAttemptSlot<TPayload, TIdentity, TTarget> {
  /** The attempt the page holds now (reactive: for rendering). */
  attempt: CommandSlotAttempt<TPayload, TIdentity, TTarget> | null
  committedKey: string | null
  /** The attempt right now, also for a callback that was captured in an earlier render. */
  get: () => CommandSlotAttempt<TPayload, TIdentity, TTarget> | null
  claim: (attempt: Omit<CommandSlotAttempt<TPayload, TIdentity, TTarget>, 'phase' | 'replay' | 'result'>) => boolean
  markSending: (key: string) => boolean
  markUncertain: (key: string, error: unknown) => boolean
  recordResendRejection: (key: string, error: unknown) => boolean
  /** The first send was rejected for sure: keep the failure with its key until a sheet has shown it. */
  recordFirstSendFailure: (key: string, error: unknown) => boolean
  block: (key: string, reason: 'access' | 'identity', error: unknown) => boolean
  release: (key: string, committed?: boolean) => boolean
}

/**
 * The attempt slot of a page: one command at a time, kept in a ref so every transition is synchronous, and mirrored in
 * state so a screen re-renders. Business-agnostic: the payload, the identity and the target are the caller's types.
 */
export function useCommandAttemptSlot<TPayload, TIdentity, TTarget>(): CommandAttemptSlot<TPayload, TIdentity, TTarget> {
  type State = CommandSlotState<TPayload, TIdentity, TTarget>
  const initial: State = useMemo(() => ({ attempt: null, committedKey: null }), [])
  const ref = useRef<State>(initial)
  const [state, setState] = useState<State>(initial)

  const dispatch = useCallback((action: CommandSlotAction<TPayload, TIdentity, TTarget>): boolean => {
    const next = commandSlotReducer(ref.current, action)
    if (next === ref.current) return false
    ref.current = next
    setState(next)
    return true
  }, [])

  const get = useCallback(() => ref.current.attempt, [])
  const claim = useCallback<CommandAttemptSlot<TPayload, TIdentity, TTarget>['claim']>(
    (attempt) =>
      dispatch({ type: 'claim', attempt: { ...attempt, phase: 'sending', replay: false, result: null } }) ||
      ref.current.attempt?.key === attempt.key,
    [dispatch],
  )
  const markSending = useCallback((key: string) => dispatch({ type: 'sending', key }), [dispatch])
  const markUncertain = useCallback((key: string, error: unknown) => dispatch({ type: 'uncertain', key, error }), [dispatch])
  const recordResendRejection = useCallback((key: string, error: unknown) => dispatch({ type: 'rejection', key, error }), [dispatch])
  const recordFirstSendFailure = useCallback((key: string, error: unknown) => dispatch({ type: 'failure', key, error }), [dispatch])
  const block = useCallback(
    (key: string, reason: 'access' | 'identity', error: unknown) => dispatch({ type: 'block', key, reason, error }),
    [dispatch],
  )
  const release = useCallback((key: string, committed = false) => dispatch({ type: 'release', key, committed }), [dispatch])

  return useMemo(
    () => ({ attempt: state.attempt, committedKey: state.committedKey, get, claim, markSending, markUncertain, recordResendRejection, recordFirstSendFailure, block, release }),
    [state, get, claim, markSending, markUncertain, recordResendRejection, recordFirstSendFailure, block, release],
  )
}
