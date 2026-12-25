import { z } from "zod";

// OpenAPI `minLength` and `maxLength` count Unicode code points. A Zod `.min()` and `.max()` count UTF-16 units, so
// an emoji outside the Basic Multilingual Plane counts as 2. These helpers count code points like the contract.

/** The number of Unicode code points of a string. */
export const codePointLength = (value: string): number => {
  let count = 0;
  for (const _ of value) count += 1;
  return count;
};

export interface BoundedTextRule {
  /** The message for a value that is not a string. */
  type: string;
  min: number;
  minMessage: string;
  max: number;
  maxMessage: string;
}

/** A string whose length is between `min` and `max` code points. */
export const zBoundedText = (rule: BoundedTextRule) =>
  z
    .string({ message: rule.type })
    .refine((value) => codePointLength(value) >= rule.min, rule.minMessage)
    .refine((value) => codePointLength(value) <= rule.max, rule.maxMessage);
