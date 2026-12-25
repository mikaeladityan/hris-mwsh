// The sign-in form schema stays in @hris/shared (forms only); the answer types come from the generated contract.
import type { ResponseAuthMeDTO } from "@/lib/contract-types";
import type { toRequestLogin } from "@hris/shared/auth/auth.schema";

export {
  RequestAuthLinkRedeemFieldsSchema,
  RequestAuthLinkRedeemSchema,
  RequestLoginSchema,
  toRequestAuthLinkRedeem,
  toRequestLogin,
} from "@hris/shared/auth/auth.schema";
export type { RequestAuthLinkRedeemFormValues } from "@hris/shared/auth/auth.schema";
export type { RequestAuthLinkRedeemDTO, ResponseAuthLinkRedeemDTO } from "@/lib/contract-types";
export type { ResponseAuthMeDTO } from "@/lib/contract-types";

/**
 * The sign-in body the web sends: `identifier` and `password`. The converter `satisfies` the contract `RequestLogin`
 * (which also allows the deprecated `email` alias), so this type narrows the wire type and never mirrors it.
 */
export type RequestLoginDTO = ReturnType<typeof toRequestLogin>;

/** Feature flags of the `/api/auth/me` answer. */
export type AuthFeatures = NonNullable<ResponseAuthMeDTO["account"]["features"]>;

// FE-only response types (not in shared)
export interface AuthProfile {
  first_name: string;
  last_name: string | null;
  photo: string | null;
}

export interface AuthUser {
  id: string;
  /** Null for an account with the hidden placeholder email (BR43). The screens show no email then. */
  email: string | null;
  status: "PENDING" | "ACTIVE" | "SUSPENDED";
  /** Slug of the account's Role (Jabatan = Division × Position). Same value as the token claim `role`. */
  role: string;
  /** Position master (level) of the Role. Optional: sessions cached before this field shipped omit it. */
  position?: { name: string; slug: string };
  /** Division of the Role. Optional for the same reason. */
  division?: { name: string; slug: string };
  permissions: string[]; // Permission.key[]
  /** `is_system` of the Role's Position — mirrors the BE requirePerm bypass. Optional: older sessions omit it. */
  is_system?: boolean;
  profile: AuthProfile;
  /** Set only from a `/api/auth/me` answer. Login and refresh carry none, so it is absent (flag `false`) until /me answers. */
  features?: AuthFeatures;
  /** True while the account must change its default password (employee BR23). The API decides; the tab only guides. */
  must_change_password?: boolean;
  /**
   * The employee that owns the account, or null when none does (schedule BR26). Set only from a `/api/auth/me` answer.
   * The web guard picks the landing shell by it. It is data, not a permission.
   */
  employee_id?: string | null;
}

/** The sign-in answer for the browser: the user only. The tokens stay on the BFF (ADR 0033 §2, BR2). */
export type ResponseLoginDTO = { user: AuthUser };
export type ResponseLogoutDTO = { ok: true };
