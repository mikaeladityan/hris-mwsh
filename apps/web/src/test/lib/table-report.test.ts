// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { downloadTableReportCsv, printTableReport, renderTableReport } from "@/lib/utils/table-report";
const report={title:"<script>title</script>",columns:[{key:"name",label:'<b>"Name"</b>'}],rows:[{name:"<img src=x onerror=alert(1)>&'"}],total:1};
afterEach(()=>vi.restoreAllMocks());
describe("shared table report lifecycle",()=>{
 it("escapes title, columns, cells and signature with repeating print headers",()=>{
  const html=renderTableReport(report,{fullName:"<script>actor</script>",position:"<&",division:"Test"});
  expect(html).not.toContain("<script>title");expect(html).not.toContain("<img src=x");expect(html).not.toContain("<script>actor");
  expect(html).toContain("&lt;img");expect(html).toContain("&quot;Name&quot;");
  expect(html).toContain("display: table-header-group");expect(html).toContain("page-break-inside: avoid");
 });
 it("opens before fetching, detaches opener, writes validated report",async()=>{
  const popup={opener:{},closed:false,document:{write:vi.fn(),close:vi.fn()},focus:vi.fn(),close:vi.fn()};
  vi.spyOn(window,"open").mockReturnValue(popup as unknown as Window);
  const load=vi.fn(async()=>{expect(window.open).toHaveBeenCalled();expect(popup.opener).toBeNull();return report;});
  await printTableReport(load);
  expect(popup.document.write).toHaveBeenCalled();expect(popup.focus).toHaveBeenCalled();
 });
 it("reports blocked popup without fetching",async()=>{
  vi.spyOn(window,"open").mockReturnValue(null);const load=vi.fn();
  await expect(printTableReport(load)).rejects.toThrow(/pop-up/);expect(load).not.toHaveBeenCalled();
 });
 it.each(["failed","empty"])("closes %s print popup",async(mode)=>{
  const popup={opener:{},closed:false,close:vi.fn()};vi.spyOn(window,"open").mockReturnValue(popup as unknown as Window);
  const load=async()=>{if(mode==="failed")throw new Error("denied");return {...report,rows:[],total:0};};
  await expect(printTableReport(load)).rejects.toThrow();expect(popup.close).toHaveBeenCalledOnce();
 });
 it("revokes download URLs and removes anchors even if click fails",()=>{
  const revoke=vi.fn();Object.defineProperty(URL,"createObjectURL",{configurable:true,value:vi.fn(()=>"blob:unit")});Object.defineProperty(URL,"revokeObjectURL",{configurable:true,value:revoke});
  vi.spyOn(HTMLAnchorElement.prototype,"click").mockImplementation(()=>{throw new Error("download failed");});
  expect(()=>downloadTableReportCsv(new Blob(["name"]),"units.csv")).toThrow("download failed");
  expect(revoke).toHaveBeenCalledWith("blob:unit");expect(document.querySelector("a")).toBeNull();
 });
});
