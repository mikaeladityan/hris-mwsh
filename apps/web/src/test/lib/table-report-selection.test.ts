import { describe, expect, it } from "vitest";
import { reportSelectionFingerprint, selectedReportIds } from "@/lib/table-report-selection";
describe("report selection context", () => {
 it("includes validated date filters", () => {
  const context = {actor:"a",dataset:"forecast",query:{start:new Date("2026-01-01")}};
  expect(reportSelectionFingerprint(context)).not.toBe(reportSelectionFingerprint({...context,query:{start:new Date("2026-02-01")}}));
 });
 it("counts only true IDs", () => expect(selectedReportIds({"1":true,"2":false,"9":true})).toEqual(["1","9"]));
 it("canonicalizes effective filters and excludes table presentation", () => {
  const base = {actor:"a",dataset:"unit",query:{search:"gram",status:"ACTIVE"}};
  expect(reportSelectionFingerprint(base)).toBe(reportSelectionFingerprint({...base,query:{status:"ACTIVE",search:"gram",page:2,take:10,sortBy:"id",sortOrder:"desc",columns:["name"]}}));
  expect(reportSelectionFingerprint(base)).not.toBe(reportSelectionFingerprint({...base,actor:"b"}));
  expect(reportSelectionFingerprint(base)).not.toBe(reportSelectionFingerprint({...base,dataset:"outlet"}));
  expect(reportSelectionFingerprint(base)).not.toBe(reportSelectionFingerprint({...base,query:{search:"piece"}}));
 });
});
