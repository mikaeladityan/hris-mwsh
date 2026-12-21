import { queryOptions } from "@tanstack/react-query";
import * as meService from "./me.service";

export const ME_KEY = "me";

export const meQueries = {
    profile: () =>
        queryOptions({
            queryKey: [ME_KEY, "profile"],
            queryFn: () => meService.getProfile(),
        }),
};
