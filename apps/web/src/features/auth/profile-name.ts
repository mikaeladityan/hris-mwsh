import type { AuthProfile } from "./auth.schema";

type Name = Pick<AuthProfile, "first_name" | "last_name">;

const parts = ({ first_name, last_name }: Name): string[] =>
  [first_name, last_name].flatMap((part) => part?.trim() || []);

export const displayName = (name: Name): string => parts(name).join(" ");

/** One letter for each part of the name, for an account without a photo. */
export const nameInitials = (name: Name): string =>
  parts(name).map((part) => [...part][0]).join("").toUpperCase();
