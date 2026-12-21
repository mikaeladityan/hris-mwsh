import prisma from "../../../config/prisma.js";
import { lockAccountSessions, stampAccountRevocation } from "../../../lib/account-session-lock.js";
import {
    UnauthorizedError,
    ValidationError,
    AppError,
} from "../../../lib/errors.js";
import { isPrismaNotFoundError } from "../../../lib/prisma-errors.js";
import { hashPassword, verifyPassword } from "../../../lib/password.js";
import { toWebp } from "../../../lib/image.js";
import {
    generateKey,
    putObject,
    deleteObject,
    presignUrl,
} from "../../../lib/s3.js";
import { roleDisplayName } from "../../../lib/rbac/role-name.js";
import { findUserOrThrow, PROFILE_ACCOUNT_SELECT } from "./me.shared.js";
import type { RequestMeProfileDTO, RequestMePasswordDTO } from "./me.schema.js";

const MAX_PHOTO_BYTES = 5 * 1024 * 1024;
const ALLOWED_MIME = ["image/jpeg", "image/png", "image/webp"] as const;

export async function getProfile(accountId: string) {
    return toProfileDTO(await findUserOrThrow(accountId));
}

export async function updateProfile(
    accountId: string,
    data: Partial<RequestMeProfileDTO>,
) {
    const { first_name, last_name, phone, whatsapp } = data;
    const user = await findUserOrThrow(accountId);
    try {
        const updated = await prisma.user.update({
            where: { id: user.id },
            data: { first_name, last_name, phone, whatsapp },
            include: { account: { select: PROFILE_ACCOUNT_SELECT } },
        });
        return toProfileDTO(updated);
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new UnauthorizedError("Account not found");
        throw err;
    }
}

export async function changePassword(
    accountId: string,
    input: RequestMePasswordDTO,
) {
    const newHash = await hashPassword(input.new_password);

    try {
        await prisma.$transaction(async (tx) => {
            await lockAccountSessions(tx, accountId);
            const account = await tx.account.findUnique({ where: { id: accountId } });
            if (!account) throw new UnauthorizedError("Account not found");

            const valid = await verifyPassword(account.password, input.current_password);
            if (!valid) throw new UnauthorizedError("Current password is incorrect");

            await tx.account.update({
                where: { id: accountId },
                data: { password: newHash },
            });
            await tx.refreshToken.updateMany({
                where: { account_id: accountId, revoked_at: null },
                data: { revoked_at: new Date() },
            });
            // BR3: the revocation time is written in this transaction, under the lock (L168).
            await stampAccountRevocation(tx, accountId);

            return { ok: true as const };
        });
        return { ok: true as const };
    } catch (err) {
        if (err instanceof UnauthorizedError) throw err;
        if (isPrismaNotFoundError(err)) throw new UnauthorizedError("Account not found");
        throw err;
    }
}

export async function uploadPhoto(accountId: string, file: File) {
    if (!ALLOWED_MIME.includes(file.type as (typeof ALLOWED_MIME)[number])) {
        throw new ValidationError("Unsupported image type");
    }
    if (file.size > MAX_PHOTO_BYTES) {
        throw new AppError("Image too large", 413, "IMAGE_TOO_LARGE");
    }

    const rawBuf = Buffer.from(await file.arrayBuffer());
    const webpBuf = await toWebp(rawBuf, { maxSize: 512, quality: 80 });

    const user = await prisma.user.findUnique({
        where: { account_id: accountId },
        select: { id: true, photo: true },
    });
    if (!user) throw new UnauthorizedError("Account not found");

    const oldKey = user.photo;
    const key = generateKey("accounts", accountId, "webp");

    // Write DB first — if this fails, nothing uploaded to S3, no orphan.
    try {
        await prisma.user.update({ where: { id: user.id }, data: { photo: key } });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new UnauthorizedError("Account not found");
        throw err;
    }

    await putObject(key, webpBuf, "image/webp");

    if (oldKey) deleteObject(oldKey).catch(() => {});

    return { photo: presignUrl(key) };
}

export async function deletePhoto(accountId: string) {
    const user = await prisma.user.findUnique({
        where: { account_id: accountId },
        select: { id: true, photo: true },
    });
    if (!user) throw new UnauthorizedError("Account not found");

    try {
        await prisma.user.update({ where: { id: user.id }, data: { photo: null } });
    } catch (err) {
        if (isPrismaNotFoundError(err)) throw new UnauthorizedError("Account not found");
        throw err;
    }
    if (user.photo) deleteObject(user.photo).catch(() => {});

    return { ok: true as const };
}

type UserWithAccount = Awaited<ReturnType<typeof findUserOrThrow>>;

function toProfileDTO(user: UserWithAccount) {
    const { account } = user;
    return {
        account: {
            id: account.id,
            email: account.email,
            status: account.status,
            role: {
                slug: account.role.slug,
                name: roleDisplayName(account.role.division, account.role.position),
                division: account.role.division,
                position: account.role.position,
            },
            created_at: account.created_at.toISOString(),
        },
        profile: {
            first_name: user.first_name,
            last_name: user.last_name,
            photo: user.photo ? presignUrl(user.photo) : null,
            phone: user.phone,
            whatsapp: user.whatsapp,
        },
    };
}
