// The address form schema stays in @hris/shared (forms only); the answer type is generated.
import type { ResponseAddressItemDTO } from "@/lib/contract-types";

export { RequestAddressSchema as RequestCreateAddressSchema } from "@hris/shared/me/address/address.schema";
export type { ResponseAddressItemDTO };

export type AddressDTO = ResponseAddressItemDTO;
