import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ApiClientError } from "@/lib/api-error";
import type {
  RequestMeReauthDTO,
  ResponseMeReauthDTO,
  ResponseMeSessionsEndedDTO,
  ResponseOkDTO,
} from "@/lib/contract-types";
import { SESSIONS_KEY, sessionsQueries } from "./sessions.queries";
import * as sessionsService from "./sessions.service";

// READ — the list of live sessions. Pass `false` under act-as: the card is hidden and the API answers 403 `ACT_AS_BLOCKED`.
export function useMeSessions(enabled = true) {
  const options = sessionsQueries.list();
  return useQuery({ queryKey: options.queryKey, queryFn: enabled ? options.queryFn : skipToken });
}

/** The list holds `step_up_valid_until` and the rows: every write below refreshes it, also when it fails with 404 or 403. */
function useRefreshSessions() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: [SESSIONS_KEY], type: "all" });
}

// FORM — the step-up password entry. Success opens the window, so the list (and its `step_up_valid_until`) is read again.
export function useFormMeReauth() {
  const refresh = useRefreshSessions();
  return useMutation<ResponseMeReauthDTO, ApiClientError, RequestMeReauthDTO>({
    mutationKey: [SESSIONS_KEY, "reauth"],
    mutationFn: (body) => sessionsService.reauth(body),
    onSuccess: () => void refresh(),
  });
}

// ACTION — end one other session. A 404 means it ended already: the list is read again in both cases.
export function useActionMeSessionEnd() {
  const refresh = useRefreshSessions();
  return useMutation<ResponseOkDTO, ApiClientError, string>({
    mutationKey: [SESSIONS_KEY, "end"],
    mutationFn: (id) => sessionsService.end(id),
    onSettled: () => void refresh(),
  });
}

// ACTION — end every other session. The current one stays.
export function useActionMeSessionEndOthers() {
  const refresh = useRefreshSessions();
  return useMutation<ResponseMeSessionsEndedDTO, ApiClientError, void>({
    mutationKey: [SESSIONS_KEY, "end-others"],
    mutationFn: () => sessionsService.endOthers(),
    onSettled: () => void refresh(),
  });
}
