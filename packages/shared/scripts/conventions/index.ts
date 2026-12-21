import { type ConventionRule } from "./_shared.js";
import { r009 } from "./r009-no-coerce.js";
import { r015 } from "./r015-form-schema.js";

export const rules: ConventionRule[] = [r009, r015];
export type { ConventionRule, Violation, Severity } from "./_shared.js";
