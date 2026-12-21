import { unwrapBff } from "@/lib/bff-result";
import { ResponseSignatureSchema } from "@hris/shared/me/signature/signature.schema";
import type { ResponseSignatureDTO } from "@hris/shared/me/signature/signature.schema";
import { postFile } from "../file-upload";
import { signatureDeleteFn, signatureGetFn } from "./signature.functions";

export const getSignature = async (): Promise<ResponseSignatureDTO | null> =>
    ResponseSignatureSchema.nullable().parse(unwrapBff(await signatureGetFn({ data: {} })));

// The file goes to the server route of this app, which checks the session, the CSRF rule, and the limits (ADR 0033 §10).
export const uploadSignature = async (file: File): Promise<ResponseSignatureDTO> =>
    ResponseSignatureSchema.parse(await postFile("/api/files/signature", file));

export const deleteSignature = async (): Promise<void> => {
    unwrapBff(await signatureDeleteFn({ data: {} }));
};
