import { z } from "zod";
import type { RequestMeProfileDTO } from "@/lib/contract-types";
import { USERNAME_RULE_MESSAGE, UsernameSchema } from "@hris/shared/lib/username";

const optionalText = (label: string, max: number) => z.string().trim().max(max, `${label} maksimal ${max} karakter`);

/**
 * The form "Profil Saya" of the employee app (schedule BR65): the profile and the username together. An empty optional field
 * is allowed and clears the value. The username is checked only when it changes, so an old value never blocks the rest.
 */
export const employeeProfileSchema = (currentUsername: string) =>
  z.object({
    first_name: z.string().trim().min(1, "Nama depan tidak boleh kosong").max(100, "Nama depan maksimal 100 karakter"),
    last_name: optionalText("Nama belakang", 100),
    phone: optionalText("Nomor telepon", 20),
    whatsapp: optionalText("Nomor WhatsApp", 20),
    username: z
      .string()
      .refine((value) => value === currentUsername || UsernameSchema.safeParse(value).success, USERNAME_RULE_MESSAGE),
  });
export type EmployeeProfileValues = z.infer<ReturnType<typeof employeeProfileSchema>>;

/** Form value → the profile request. The username has its own request. */
export const toProfileRequest = (values: EmployeeProfileValues) =>
  ({
    first_name: values.first_name,
    last_name: values.last_name || null,
    phone: values.phone || null,
    whatsapp: values.whatsapp || null,
  }) satisfies RequestMeProfileDTO;
