import { unwrapBff } from "@/lib/bff-result";
import type { QuerySettingsScopeTargetDTO, ResponseSettingsScopeTargetListDTO } from "@/lib/contract-types";
import { scopeTargetListFn } from "./scope-target.functions";

// Gate `settings:read`. A company-bound target outside the actor's scope is left out (404 for a direct read).
export const list = async (query: QuerySettingsScopeTargetDTO): Promise<ResponseSettingsScopeTargetListDTO> =>
    unwrapBff(await scopeTargetListFn({ data: { query } }));
