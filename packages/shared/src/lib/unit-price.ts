import { z } from "zod";
import { hasMaxDecimals } from "./decimal.js";

// Unit prices (RM ↔ supplier master and PO lines) carry up to 4 decimals (columns Decimal(20,4));
// line totals, charges, terms and totals stay at 2.
export const UNIT_PRICE_DECIMALS = 4;

export const UnitPriceSchema = z.number().finite().min(0).max(1_000_000_000)
  .refine(hasMaxDecimals(UNIT_PRICE_DECIMALS), "Maksimal 4 angka desimal");
export type UnitPriceDTO = z.infer<typeof UnitPriceSchema>;
