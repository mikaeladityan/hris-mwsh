import { unwrapBff } from "@/lib/bff-result";
import type {
  RequestMeReauthDTO,
  ResponseMeReauthDTO,
  ResponseMeSessionListDTO,
  ResponseMeSessionsEndedDTO,
  ResponseOkDTO,
} from "@/lib/contract-types";
import { reauthFn, sessionEndFn, sessionsEndOthersFn, sessionsListFn } from "./sessions.functions";

/** The live sessions of the own account and the end of the step-up window. */
export const list = async (): Promise<ResponseMeSessionListDTO> => unwrapBff(await sessionsListFn({ data: {} }));

/** Ends one other session. 403 `REAUTH_REQUIRED` means the step-up window is closed (`isReauthRequired`). 404: it ended already. */
export const end = async (id: string): Promise<ResponseOkDTO> => unwrapBff(await sessionEndFn({ data: { params: { id } } }));

/** Ends every other live session. The current one stays. */
export const endOthers = async (): Promise<ResponseMeSessionsEndedDTO> => unwrapBff(await sessionsEndOthersFn());

/** The password entry that opens the 5-minute step-up window. A wrong password is a 401 that keeps the session. */
export const reauth = async (body: RequestMeReauthDTO): Promise<ResponseMeReauthDTO> => unwrapBff(await reauthFn({ data: { body } }));
