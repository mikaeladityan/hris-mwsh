// The name and the initials of an account (schedule BR64, BR65).
import { describe, expect, it } from "vitest";
import { displayName, nameInitials } from "@/features/auth/profile-name";

describe("displayName", () => {
  it("joins the names and drops a missing last name", () => {
    expect(displayName({ first_name: "Ratna", last_name: "Wulandari" })).toBe("Ratna Wulandari");
    expect(displayName({ first_name: "Ratna", last_name: null })).toBe("Ratna");
    expect(displayName({ first_name: "Ratna", last_name: " " })).toBe("Ratna");
  });
});

describe("nameInitials", () => {
  it("takes one letter of each part, and survives an empty part", () => {
    expect(nameInitials({ first_name: "ratna", last_name: "wulandari" })).toBe("RW");
    expect(nameInitials({ first_name: "Ratna", last_name: null })).toBe("R");
    expect(nameInitials({ first_name: "", last_name: " " })).toBe("");
  });
});
