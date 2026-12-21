import { type ConventionRule } from "./_shared.js";
import { f001 } from "./f001-no-any.js";
import { f002 } from "./f002-mutation-hook-naming.js";
import { f003 } from "./f003-component-line-limit.js";
import { f004 } from "./f004-usemutation-generic.js";
import { f005 } from "./f005-no-schema-mirror.js";
import { f006 } from "./f006-no-unknown-return.js";
import { fs1 } from "./fs1-no-cross-feature-service-import.js";
import { f007 } from "./f007-no-coerce.js";
import { f008 } from "./f008-column-label.js";
import { fa01 } from "./fa01-route-file-shape.js";
import { fa02 } from "./fa02-api-call-in-service.js";
import { fa05 } from "./fa05-deep-relative-import.js";
import { fa06 } from "./fa06-literal-query-key.js";
import { fd04 } from "./fd04-validate-search-parse.js";

export const rules: ConventionRule[] = [f001, f002, f003, f004, f005, f006, fs1, f007, f008, fa01, fa02, fa05, fa06, fd04];
export type { ConventionRule, Violation, Severity } from "./_shared.js";
