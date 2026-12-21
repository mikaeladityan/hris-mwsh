import { QueryClient } from "@tanstack/react-query";

export function MakeQueryClient() {
    return new QueryClient({
        defaultOptions: {
            queries: {
                refetchOnWindowFocus: false,
                retry: (failureCount, error) => {
                    const status = (error as { status?: number }).status;
                    // 401/403 = auth decision already final. 429 = rate-limited; retrying
                    // immediately just re-triggers the same block, so back off instead.
                    if (status && [401, 403, 429].includes(status)) return false;
                    return failureCount < 2;
                },
                staleTime: 15 * 60 * 1000,
                gcTime: 5 * 60 * 1000,
            },
        },
    });
}
