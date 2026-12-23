import { expect, test } from "bun:test";
import { EmployeeStatuses, Genders } from "../enums.js";
import {
  RequestEmployeeAccountEmailSchema,
  RequestEmployeeCreateSchema,
  RequestEmployeeStatusChangeSchema,
  RequestEmployeeUpdateSchema,
  toRequestEmployeeAccountEmail,
  toRequestEmployeeCreate,
  toRequestEmployeeStatusChange,
  toRequestEmployeeUpdate,
} from "./employee.schema.js";

const key = "3f2504e0-4f89-41d3-9a0c-0305e82c3301";
const id = "aaaaaaaa-0000-0000-0000-000000000002";

const createBody = {
  company_id: id,
  full_name: "Budi Santoso",
  join_date: "2026-12-22",
  email: "budi@example.com",
  division_id: id,
  position_id: id,
  location_id: id,
  employee_type_id: id,
  work_arrangement_id: id,
  idempotency_key: key,
};

test("enums: the status list has the seven states and the gender list has two values", () => {
  expect(EmployeeStatuses).toEqual(["DRAFT", "PRE_ONBOARDING", "ACTIVE", "SUSPENDED", "OFFBOARDING", "INACTIVE", "CANCELLED"]);
  expect(Genders).toEqual(["MALE", "FEMALE"]);
});

test("create: the required fields pass and the optional fields become null", () => {
  const body = toRequestEmployeeCreate(RequestEmployeeCreateSchema.parse(createBody));
  expect(body).toEqual({
    ...createBody,
    preferred_name: null,
    birth_date: null,
    gender: null,
    phone: null,
    personal_email: null,
    birth_place: null,
    religion: null,
    marital_status: null,
    blood_type: null,
    manager_id: null,
  });
});

test("create: the login email is optional; a missing or empty one is left out of the body (T49, BR43)", () => {
  const { email: _email, ...withoutEmail } = createBody;
  const missing = RequestEmployeeCreateSchema.safeParse(withoutEmail);
  expect(missing.success).toBe(true);
  if (missing.success) expect(toRequestEmployeeCreate(missing.data).email).toBeUndefined();
  const empty = RequestEmployeeCreateSchema.parse({ ...createBody, email: "" });
  expect("email" in JSON.parse(JSON.stringify(toRequestEmployeeCreate(empty)))).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, email: "bukan-email" }).success).toBe(false);
});

test("create: the personal lists accept a listed value and an empty select; an unlisted value fails", () => {
  const values = RequestEmployeeCreateSchema.parse({ ...createBody, religion: "OTHERS", marital_status: "", blood_type: "AB" });
  const body = toRequestEmployeeCreate(values);
  expect(body.religion).toBe("OTHERS");
  expect(body.marital_status).toBeNull();
  expect(body.blood_type).toBe("AB");
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, religion: "OTHER" }).success).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, blood_type: "A+" }).success).toBe(false);
});

test("update: the NIK is 16 digits, an empty NIK clears it, and the sensitive fields map to the wire keys", () => {
  expect(RequestEmployeeUpdateSchema.safeParse({ nik: "123" }).success).toBe(false);
  expect(RequestEmployeeUpdateSchema.safeParse({ nik: "12345678901234567" }).success).toBe(false);
  const values = RequestEmployeeUpdateSchema.parse({ nik: "3201010101010001", address_id_card: "", grade: "G3" });
  expect(JSON.stringify(toRequestEmployeeUpdate(values))).toBe('{"grade":"G3","nik":"3201010101010001","address_id_card":null}');
  const cleared = RequestEmployeeUpdateSchema.parse({ nik: "" });
  expect(JSON.stringify(toRequestEmployeeUpdate(cleared))).toBe('{"nik":null}');
});

test("create: an empty optional text becomes null and a filled one stays", () => {
  const values = RequestEmployeeCreateSchema.parse({
    ...createBody,
    preferred_name: "",
    phone: "081234567890",
    personal_email: "budi.pribadi@example.com",
    birth_date: "1990-05-17",
    gender: "MALE",
    manager_id: id,
  });
  const body = toRequestEmployeeCreate(values);
  expect(body.preferred_name).toBeNull();
  expect(body.phone).toBe("081234567890");
  expect(body.personal_email).toBe("budi.pribadi@example.com");
  expect(body.birth_date).toBe("1990-05-17");
  expect(body.gender).toBe("MALE");
  expect(body.manager_id).toBe(id);
});

test("create: the employee number is not a field; an unknown key fails", () => {
  const result = RequestEmployeeCreateSchema.safeParse({ ...createBody, employee_number: "MDL202612220001" });
  expect(result.success).toBe(false);
});

test("create: a missing required field, a bad email, or a bad date fails with the field path", () => {
  const missing = RequestEmployeeCreateSchema.safeParse({ ...createBody, full_name: "" });
  expect(missing.success).toBe(false);
  if (!missing.success) expect(missing.error.issues[0]?.path).toEqual(["full_name"]);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, email: "bukan-email" }).success).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, join_date: "2026-02-30" }).success).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, company_id: "x" }).success).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, full_name: "a".repeat(201) }).success).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, phone: "1".repeat(21) }).success).toBe(false);
  expect(RequestEmployeeCreateSchema.safeParse({ ...createBody, gender: "OTHER" }).success).toBe(false);
});

test("update: one changed field passes; an empty body fails", () => {
  const values = RequestEmployeeUpdateSchema.parse({ full_name: "Budi S." });
  // JSON drops the undefined keys, so this checks that only the changed key is sent.
  expect(JSON.stringify(toRequestEmployeeUpdate(values))).toBe('{"full_name":"Budi S."}');
  expect(RequestEmployeeUpdateSchema.safeParse({}).success).toBe(false);
});

test("update: an empty optional text clears the field with null", () => {
  const values = RequestEmployeeUpdateSchema.parse({ phone: "" });
  expect(JSON.stringify(toRequestEmployeeUpdate(values))).toBe('{"phone":null}');
});

test("account email (BR56): a valid email passes; empty, bad shape, and over 100 characters fail", () => {
  const values = RequestEmployeeAccountEmailSchema.parse({ email: "budi@example.com" });
  expect(toRequestEmployeeAccountEmail(values)).toEqual({ email: "budi@example.com" });
  expect(RequestEmployeeAccountEmailSchema.safeParse({ email: "" }).success).toBe(false);
  expect(RequestEmployeeAccountEmailSchema.safeParse({ email: "budi" }).success).toBe(false);
  expect(RequestEmployeeAccountEmailSchema.safeParse({ email: `${"a".repeat(96)}@x.id` }).success).toBe(false);
});

test("status change: a state, a reason, and an optional note pass", () => {
  const values = RequestEmployeeStatusChangeSchema.parse({ to_status: "SUSPENDED", reason_id: id, note: "" });
  expect(toRequestEmployeeStatusChange(values)).toEqual({ to_status: "SUSPENDED", reason_id: id, note: null });
  expect(RequestEmployeeStatusChangeSchema.safeParse({ to_status: "UNKNOWN", reason_id: id }).success).toBe(false);
  expect(RequestEmployeeStatusChangeSchema.safeParse({ to_status: "ACTIVE" }).success).toBe(false);
  expect(RequestEmployeeStatusChangeSchema.safeParse({ to_status: "ACTIVE", reason_id: id, note: "a".repeat(501) }).success).toBe(false);
});
