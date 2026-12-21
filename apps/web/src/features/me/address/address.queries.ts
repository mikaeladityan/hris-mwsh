import { queryOptions } from "@tanstack/react-query";
import * as meAddressService from "./address.service";

export const ME_ADDRESS_KEY = "me.address";

export const meAddressQueries = {
    list: () =>
        queryOptions({
            queryKey: [ME_ADDRESS_KEY, "list"],
            queryFn: () => meAddressService.list(),
        }),
};
