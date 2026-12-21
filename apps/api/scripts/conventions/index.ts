import { type ConventionRule } from "./_shared.js";
import { r001 } from "./r001-no-any.js";
import { r002 } from "./r002-log-activity.js";
import { r003 } from "./r003-transaction.js";
import { r004 } from "./r004-api-response.js";
import { r005 } from "./r005-schema-dto.js";
import { r006 } from "./r006-route-default-export.js";
import { r007 } from "./r007-single-mutation-catch.js";
import { r008 } from "./r008-no-unknown-return.js";
import { r009 } from "./r009-no-coerce.js";
import { r010 } from "./r010-raw-sql-utc-now.js";
import { r011 } from "./r011-transaction-client.js";
import { r012 } from "./r012-void-best-effort.js";
import { r013 } from "./r013-decimal-rounding.js";

export const rules: ConventionRule[] = [r001, r002, r003, r004, r005, r006, r007, r008, r009, r010, r011, r012, r013];
export type { ConventionRule, Violation, Severity } from "./_shared.js";
