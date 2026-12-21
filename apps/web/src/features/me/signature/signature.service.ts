import { unwrapBff } from "@/lib/bff-result";
import type { ResponseSignatureDTO } from "@/lib/contract-types";
import { postFile } from "../file-upload";
import { signatureDeleteFn, signatureGetFn } from "./signature.functions";

export const getSignature = async (): Promise<ResponseSignatureDTO | null> =>
    unwrapBff(await signatureGetFn({ data: {} }));

// The file goes to the server route of this app, which checks the session, the CSRF rule, and the limits (ADR 0033 §10).
export const uploadSignature = async (file: File): Promise<ResponseSignatureDTO> =>
    postFile("/api/files/signature", file);

export const deleteSignature = async (): Promise<void> => {
    unwrapBff(await signatureDeleteFn({ data: {} }));
};
