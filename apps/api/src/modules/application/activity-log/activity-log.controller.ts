import type { Context } from "hono";
import { randomUUID } from "node:crypto";
import { sendSuccess } from "../../../lib/api.response.js";
import { getValidated } from "../../../lib/validator.js";
import { ConflictError, NotFoundError } from "../../../lib/errors.js";
import { listActivityLogs } from "./activity-log.service.js";
import { jobActorFields, logActivity } from "../../../lib/activity-logger.js";
import {
  acquireCleanLock,
  getCleanupQueue,
  releaseCleanLock,
} from "../../../queues/activity-log.queue.js";
import type {
  QueryActivityLogDTO,
  RequestActivityLogDTO,
  ParamActivityLogDTO,
} from "./activity-log.schema.js";

export const listActivityLogsHandler = async (c: Context) => {
  const query = getValidated<QueryActivityLogDTO>(c, "query");
  return sendSuccess(c, await listActivityLogs(query), 200);
};

function isCleanResult(v: unknown): v is { deleted: number } {
  return typeof v === "object" && v !== null && typeof (v as { deleted?: unknown }).deleted === "number";
}

export const enqueueCleanHandler = async (c: Context) => {
  const body = getValidated<RequestActivityLogDTO>(c, "json");
  const user = c.get("user");
  const actor = user ? jobActorFields(user) : { actorEmail: "system@system.local" };

  const jobId = randomUUID();
  const locked = await acquireCleanLock(jobId);
  if (!locked) throw new ConflictError("Pembersihan log sedang berjalan");

  try {
    await getCleanupQueue().add("clean", { ...body, ...actor }, { jobId });
    await logActivity(
      c,
      "CLEAN",
      `Memulai pembersihan log lebih lama dari ${body.days} hari`,
    );
    return sendSuccess(c, { jobId }, 202);
  } catch (e) {
    await releaseCleanLock(jobId);
    throw e;
  }
};

export const cleanStatusHandler = async (c: Context) => {
  const { jobId } = getValidated<ParamActivityLogDTO>(c, "param");
  const job = await getCleanupQueue().getJob(jobId);
  if (!job) throw new NotFoundError("Job tidak ditemukan");

  const state = await job.getState();
  const deleted = isCleanResult(job.returnvalue) ? job.returnvalue.deleted : undefined;
  return sendSuccess(c, { jobId, status: state, deleted }, 200);
};
