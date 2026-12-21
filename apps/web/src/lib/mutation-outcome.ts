import { ApiClientError, ApiOutcomeUnknownError, apiErrorCode } from './api-error'

export type MutationOutcomeClassification = 'uncertain' | 'failure'

/** Classify only failures whose response gives enough evidence to know the command did not commit. */
export function classifyMutationOutcome(error: unknown): MutationOutcomeClassification {
  if (error instanceof ApiOutcomeUnknownError) return 'uncertain'
  if (!(error instanceof ApiClientError)) return 'uncertain'

  if (error.status >= 500 && error.status < 600) {
    const code = apiErrorCode(error)
    return code === undefined || code === 'INTERNAL_SERVER_ERROR' ? 'uncertain' : 'failure'
  }

  if (error.status >= 400 && error.status < 500) {
    return error.body === null || error.body === undefined ? 'uncertain' : 'failure'
  }

  return 'uncertain'
}
