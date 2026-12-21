import { describe, expectTypeOf, it } from "vitest";
import type { addressCreateFn } from "@/features/me/address/address.functions";
import type { meProfileFn } from "@/features/me/me.functions";
import type { uploadPhoto } from "@/features/me/me.service";
import type { SuccessData } from "@/lib/api.server";
import type { BffResult, Wire } from "@/lib/bff-result";

// Type-level guard (checked by `tsc`): the answer of a server function is the success data of its contract operation.
// A drift of the contract type breaks the typecheck here and in the services that return the data without a cast.
describe("server function result types", () => {
  it("types the answer of a server function from the contract operation", () => {
    expectTypeOf<Awaited<ReturnType<typeof meProfileFn>>>().toEqualTypeOf<BffResult<Wire<SuccessData<"/api/app/me", "get">>>>();
    expectTypeOf<Awaited<ReturnType<typeof addressCreateFn>>>().toEqualTypeOf<
      BffResult<Wire<SuccessData<"/api/app/me/addresses", "post">>>
    >();
  });

  it("types the photo upload from the contract operation of its file route", () => {
    expectTypeOf<ReturnType<typeof uploadPhoto>>().toEqualTypeOf<Promise<Wire<SuccessData<"/api/app/me/photo", "post">>>>();
  });

  it("keeps the contract fields of the data", () => {
    type Profile = SuccessData<"/api/app/me", "get">;
    expectTypeOf<Wire<Profile>>().toHaveProperty("account");
  });
});
