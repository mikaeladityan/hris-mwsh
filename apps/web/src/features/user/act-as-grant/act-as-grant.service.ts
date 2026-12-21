import { unwrapBff } from "@/lib/bff-result";
import {
    ResponseActAsGrantSchema,
    type RequestActAsGrantDTO,
    type ResponseActAsGrantDTO,
} from "@hris/shared/user/act-as-grant.schema";
import { actAsGrantGetFn, actAsGrantRevokeFn, actAsGrantSaveFn } from "./act-as-grant.functions";

export const get = async (accountId: string): Promise<ResponseActAsGrantDTO> =>
    ResponseActAsGrantSchema.parse(unwrapBff(await actAsGrantGetFn({ data: { params: { id: accountId } } })));

export const save = async (accountId: string, body: RequestActAsGrantDTO): Promise<ResponseActAsGrantDTO> =>
    ResponseActAsGrantSchema.parse(
        unwrapBff(await actAsGrantSaveFn({ data: { params: { id: accountId }, body } })),
    );

export const revoke = async (accountId: string): Promise<void> => {
    unwrapBff(await actAsGrantRevokeFn({ data: { params: { id: accountId } } }));
};
