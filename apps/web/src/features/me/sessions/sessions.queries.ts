import { queryOptions } from "@tanstack/react-query";
import * as sessionsService from "./sessions.service";

export const SESSIONS_KEY = "me.sessions";

export const sessionsQueries = {
  list: () =>
    queryOptions({
      queryKey: [SESSIONS_KEY, "list"],
      queryFn: () => sessionsService.list(),
    }),
};
