import { randomUUID } from "node:crypto";
import type { NotificationType, Prisma } from "@prisma/client";

// Bell inbox writer. The caller owns the transaction and the business rule: it names the recipient accounts.
// This helper knows no feature rule (A08).

export type CreateNotificationInput = {
    account_id: string;
    title: string;
    message: string;
    /** In-app path that the bell opens, for example `/me`. Null or absent: the row has no target. */
    link?: string | null;
    type?: NotificationType;
};

const INSERT_CHUNK_SIZE = 500;

/** Write one notification row. Returns its slug. */
export const createNotification = async (tx: Prisma.TransactionClient, input: CreateNotificationInput): Promise<string> => {
    const slug = `ntf-${randomUUID()}`;
    await tx.notification.create({
        data: {
            slug,
            account_id: input.account_id,
            title: input.title,
            message: input.message,
            link: input.link ?? null,
            type: input.type ?? "GENERAL",
        },
    });
    return slug;
};

/**
 * Write the same notification to many accounts: one `createMany` per 500 recipients (D09, D03), all inside the caller's
 * transaction. Returns the number of rows written.
 */
export const notifyAccounts = async (
    tx: Prisma.TransactionClient,
    accountIds: readonly string[],
    input: Omit<CreateNotificationInput, "account_id">,
): Promise<number> => {
    const rows = [...new Set(accountIds)].map((accountId) => ({
        slug: `ntf-${randomUUID()}`,
        account_id: accountId,
        title: input.title,
        message: input.message,
        link: input.link ?? null,
        type: input.type ?? "GENERAL",
    }));
    let written = 0;
    for (let start = 0; start < rows.length; start += INSERT_CHUNK_SIZE) {
        const created = await tx.notification.createMany({ data: rows.slice(start, start + INSERT_CHUNK_SIZE) });
        written += created.count;
    }
    return written;
};
