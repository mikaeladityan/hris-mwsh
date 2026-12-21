import type { Context } from "hono";
import prisma from "../config/prisma.js";
import { logger } from "./logger.js";
import type { RequestUser } from "../types/index.js";
import type { LogActivities, Prisma } from "@prisma/client";

/**
 * Who an activity log entry names (docs/modules/act-as/flow.md → Activity log identity).
 * In act-as, `email` is the real actor and `actAsTargetEmail` is the account acted as (BR12).
 */
export type AuditIdentity = { email: string; actAsTargetEmail?: string };
/** A bare email serves paths with no act-as session: login and logout. */
export type AuditActor = string | AuditIdentity;

export const auditIdentityOf = (user: Pick<RequestUser, "email" | "act">): AuditIdentity =>
    user.act ? { email: user.act.email, actAsTargetEmail: user.email } : { email: user.email };

/** The job payload fields for a request user. `actorEmail` stays the business identity. */
export const jobActorFields = (
    user: Pick<RequestUser, "email" | "act">,
): { actorEmail: string; actAsActorEmail?: string } =>
    user.act ? { actorEmail: user.email, actAsActorEmail: user.act.email } : { actorEmail: user.email };

/** The audit identity of a queued job from its payload fields. */
export const auditIdentityFromJob = (
    payload: { actorEmail: string; actAsActorEmail?: string | undefined },
): AuditIdentity =>
    payload.actAsActorEmail
        ? { email: payload.actAsActorEmail, actAsTargetEmail: payload.actorEmail }
        : { email: payload.actorEmail };

const toIdentity = (actor: AuditActor): AuditIdentity =>
    typeof actor === "string" ? { email: actor } : actor;

// The prefix comes first, so a long description loses its end, not the prefix (BR12).
const describeFor = ({ actAsTargetEmail }: AuditIdentity, description: string): string => {
    const full = actAsTargetEmail ? `[act-as ${actAsTargetEmail}] ${description}` : description;
    return full.length > 255 ? full.substring(0, 252) + "..." : full;
};

export async function logActivityForTransaction(
    tx: Prisma.TransactionClient,
    actor: AuditActor,
    activity: LogActivities,
    description: string,
): Promise<void> {
    const identity = toIdentity(actor);
    await tx.loggingActivity.create({
        data: {
            email: identity.email,
            activity,
            description: describeFor(identity, description),
        },
    });
}

/**
 * Log activity to database with an explicit actor: a bare email or an audit identity.
 * Fail-safe: swallows errors so it doesn't break the main request.
 */
export async function logActivityFor(
    actor: AuditActor,
    activity: LogActivities,
    description: string,
): Promise<void> {
    const identity = toIdentity(actor);
    try {
        await prisma.loggingActivity.create({
            data: {
                email: identity.email,
                activity,
                description: describeFor(identity, description),
            },
        });
    } catch (error) {
        logger.error("Failed to write activity log", { error, email: identity.email, activity, description });
    }
}

export type ActivityEntry = { activity: LogActivities; description: string };

/**
 * Log many activity entries in one statement, in the order of the list (D09, S22).
 * Same identity rule and description limit as `logActivityFor`. Fail-safe: swallows errors.
 */
export async function logActivitiesFor(actor: AuditActor, entries: readonly ActivityEntry[]): Promise<void> {
    if (entries.length === 0) return;
    const identity = toIdentity(actor);
    try {
        await prisma.loggingActivity.createMany({
            data: entries.map(({ activity, description }) => ({
                email: identity.email,
                activity,
                description: describeFor(identity, description),
            })),
        });
    } catch (error) {
        logger.error("Failed to write activity log", { error, email: identity.email, count: entries.length });
    }
}

/** Batch form of `logActivity`: the identity of the request user from Context. */
export async function logActivities(c: Context, entries: readonly ActivityEntry[]): Promise<void> {
    const user = c.get("user") as RequestUser | undefined;
    await logActivitiesFor(user ? auditIdentityOf(user) : "system@system.local", entries);
}

/**
 * Log activity to database using the identity of the request user from Context.
 * Fail-safe: swallows errors so it doesn't break the main request.
 */
export async function logActivity(
    c: Context,
    activity: LogActivities,
    description: string,
): Promise<void> {
    const user = c.get("user") as RequestUser | undefined;
    await logActivityFor(user ? auditIdentityOf(user) : "system@system.local", activity, description);
}
