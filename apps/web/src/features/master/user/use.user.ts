import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import { useDebounce } from "@/shared/hooks";
import { masterUserQueries } from "./user.queries";
import type { QueryMasterUserDTO, ResponseMasterUserDTO } from "./user.schema";

// ─── READ ─────────────────────────────────────────────────────────
export function useMasterUser(params?: QueryMasterUserDTO) {
    const q = useQuery(masterUserQueries.list(params));
    return {
        users: q.data?.items ?? [],
        total: q.data?.total ?? 0,
        isLoading: q.isLoading,
        isError: q.isError,
        isFetching: q.isFetching,
        error: q.error,
    };
}

const SELECT_TAKE = 20;

export interface UseMasterUserSelect {
    search: string;
    setSearch: (value: string) => void;
    options: ResponseMasterUserDTO[];
    isLoading: boolean;
    isFetching: boolean;
    isError: boolean;
    /** True only on a 403 (`master:user:read` denied), not on transient failures. */
    isForbidden: boolean;
}

// ─── SELECT (debounced server-side search for a typeahead/combobox) ─
export function useMasterUserSelect(): UseMasterUserSelect {
    const [search, setSearch] = useState("");
    const debounced = useDebounce(search, 500);
    const params = useMemo<QueryMasterUserDTO>(
        () => ({ search: debounced || undefined, page: 1, take: SELECT_TAKE }),
        [debounced],
    );
    const { users, isLoading, isFetching, isError, error } = useMasterUser(params);
    const isForbidden = error instanceof ApiClientError && error.status === 403;

    return { search, setSearch, options: users, isLoading, isFetching, isError, isForbidden };
}
