import type { Context } from "hono";
import { sendSuccess } from "../../../../lib/api.response.js";
import { logActivityFor } from "../../../../lib/activity-logger.js";
import { getValidated } from "../../../../lib/validator.js";
import type { RequestUser } from "../../../../types/index.js";
import type { QueryActAsTargetDTO, RequestActAsSessionStartDTO } from "./act-as.schema.js";
import * as ActAsService from "./act-as.service.js";

type ActAsContext = Context<{ Variables: { user: RequestUser } }>;

// The real actor of the request: the token account, or `act` for an act-as token. The session entries
// name the actor in `email` and carry their own text, so they use the bare email, not the BR12 prefix.
const actorOf = (c: ActAsContext) => {
    const { act, id, email } = c.var.user;
    return act ? { id: act.id, email: act.email } : { id, email };
};

const authIssuedAt = (c: ActAsContext) => (c.var.user.iat ? new Date(c.var.user.iat) : undefined);

export async function statusHandler(c: ActAsContext) {
    return sendSuccess(c, await ActAsService.getStatus(c.var.user));
}

export async function listTargetsHandler(c: ActAsContext) {
    const query = getValidated<QueryActAsTargetDTO>(c, "query");
    return sendSuccess(c, await ActAsService.listTargets(c.var.user.id, query));
}

export async function startSessionHandler(c: ActAsContext) {
    const { target_account_id } = getValidated<RequestActAsSessionStartDTO>(c, "json");
    const actor = actorOf(c);
    const { response, replacedTargetEmail, until } = await ActAsService.startSession(actor, target_account_id, authIssuedAt(c));
    if (replacedTargetEmail) {
        await logActivityFor(actor.email, "LOGOUT", `Selesai act-as sebagai ${replacedTargetEmail} (diganti)`);
    }
    await logActivityFor(actor.email, "LOGIN", `Mulai act-as sebagai ${response.target.email} sampai ${until}`);
    return sendSuccess(c, response, 201);
}

export async function resumeSessionHandler(c: ActAsContext) {
    const actor = actorOf(c);
    const { response, until } = await ActAsService.resumeSession(actor, authIssuedAt(c));
    // R002 needs an entry on every write. A resume issues a new act-as token, so it is logged (flow.md says none: finding).
    await logActivityFor(actor.email, "LOGIN", `Lanjut act-as sebagai ${response.target.email} sampai ${until}`);
    return sendSuccess(c, response);
}

export async function endSessionHandler(c: ActAsContext) {
    const actor = actorOf(c);
    const result = await ActAsService.endSession(actor.id, c.var.user.act?.sid);
    if (result.ended) {
        const suffix = result.reason ? ` (${result.reason})` : "";
        await logActivityFor(actor.email, "LOGOUT", `Selesai act-as sebagai ${result.targetEmail}${suffix}`);
    }
    return sendSuccess(c, { ended: result.ended });
}
