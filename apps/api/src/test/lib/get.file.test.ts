import { describe, expect, test } from "bun:test";
import { Hono } from "hono";
import { AppError } from "../../lib/errors.js";
import { GetUploadedFile } from "../../lib/get.file.js";

const uploadApp = (sizeErrorStatus?: 400 | 413) => {
  const app = new Hono();
  app.onError((error, c) => {
    const status = error instanceof AppError ? error.statusCode : 500;
    return new Response(JSON.stringify({ status }), { status, headers: { "content-type": "application/json" } });
  });
  app.post("/", async (c) => {
    await GetUploadedFile(c, sizeErrorStatus);
    return c.text("ok");
  });
  return app;
};

// ADR 0024 §5 and §8 item 8: every CSV upload accepts the Excel CSV type and refuses a renamed .xlsx or .xls (AC91,
// AC92 of item stock; AC6, AC17 of ADR 0024). The S7d opt-in `excelCompat` was dropped at the back-merge of #672.
const XLSX_BYTES = [0x50, 0x4b, 0x03, 0x04];
const OLE2_BYTES = [0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1];
const XLSX_TEXT = "File Excel (.xlsx) tidak didukung. Simpan sebagai CSV.";

const compatApp = () => {
  const app = new Hono();
  app.onError((error) => {
    const status = error instanceof AppError ? error.statusCode : 500;
    const body = error instanceof AppError ? { code: error.code, message: error.message } : {};
    return new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
  });
  app.post("/", async (c) => {
    const buffer = await GetUploadedFile(c, 413);
    return c.text(`ok ${buffer.length}`);
  });
  return app;
};
// Bun reads the type of a multipart file part from the file name extension, not from the part header (probe on
// Bun 1.4.5: a part named stock.csv always reads as text/csv). The name carries the type that the test needs.
const EXTENSION_OF_TYPE: Record<string, string> = {
  "application/vnd.ms-excel": "xls",
  "text/csv": "csv",
  "application/octet-stream": "bin",
  "application/pdf": "pdf",
};
const send = (app: Hono, content: BlobPart, type: string) => {
  const data = new FormData();
  data.append("file", new File([content], `stock.${EXTENSION_OF_TYPE[type]}`, { type }));
  return app.request("/", { method: "POST", body: data });
};
const zipFile = () => new Uint8Array([...XLSX_BYTES, 0x14, 0x00, 0x06, 0x00]);
const ole2File = () => new Uint8Array([...OLE2_BYTES, 0x00, 0x00, 0x00, 0x00]);

describe("GetUploadedFile Excel gate (ADR 0024 §5; AC91, AC92)", () => {
  test("accepts application/vnd.ms-excel for a real CSV", async () => {
    const res = await send(compatApp(), "SKU;QTY\nA;1\n", "application/vnd.ms-excel");

    expect(res.status).toBe(200);
  });

  test.each(["application/vnd.ms-excel", "text/csv", "application/octet-stream"])(
    "refuses the bytes 50 4B 03 04 sent as %s with 400 XLSX_NOT_SUPPORTED",
    async (type) => {
      const res = await send(compatApp(), zipFile(), type);

      expect(res.status).toBe(400);
      expect(await res.json()).toEqual({ code: "XLSX_NOT_SUPPORTED", message: XLSX_TEXT });
    },
  );

  test.each(["application/vnd.ms-excel", "text/csv", "application/octet-stream"])(
    "refuses the OLE2 bytes D0 CF 11 E0 A1 B1 1A E1 (legacy .xls) sent as %s with 400 XLSX_NOT_SUPPORTED",
    async (type) => {
      const res = await send(compatApp(), ole2File(), type);

      expect(res.status).toBe(400);
      expect(await res.json()).toEqual({ code: "XLSX_NOT_SUPPORTED", message: XLSX_TEXT });
    },
  );

  test("a CSV that starts with a partial OLE2 signature passes the byte check", async () => {
    const res = await send(compatApp(), new Uint8Array([0xd0, 0xcf, 0x11, 0xe0, 0x41, 0x0a]), "text/csv");

    expect(res.status).toBe(200);
  });

  test("still refuses a PDF type with the old message", async () => {
    const res = await send(compatApp(), "%PDF-1.4", "application/pdf");

    expect(res.status).toBe(400);
    expect(await res.json()).toEqual({ code: "BAD_REQUEST", message: "Format file tidak valid. Hanya .csv yang diterima" });
  });

  test("checks the size before the bytes: a ZIP file over the limit answers 413", async () => {
    const big = new Uint8Array(10 * 1024 * 1024 + 1);
    big.set(XLSX_BYTES);

    const res = await send(compatApp(), big, "text/csv");

    expect(res.status).toBe(413);
  });

  test("a CSV that starts with other bytes passes the byte check", async () => {
    const res = await send(compatApp(), "PK\n1,2\n", "text/csv");

    expect(res.status).toBe(200);
  });

});

describe("GetUploadedFile size status", () => {
  test("retains 400 by default and supports an explicit 413 response", async () => {
    const form = () => {
      const data = new FormData();
      data.append("file", new File([new Uint8Array(10 * 1024 * 1024 + 1)], "large.csv", { type: "text/csv" }));
      return data;
    };
    const legacy = await uploadApp().request("/", { method: "POST", body: form() });
    const recipe = await uploadApp(413).request("/", { method: "POST", body: form() });
    expect(legacy.status).toBe(400);
    expect(recipe.status).toBe(413);
  });
});

const detailedApp = () => {
  const app = new Hono();
  app.onError((error) => {
    const status = error instanceof AppError ? error.statusCode : 500;
    const body = error instanceof AppError
      ? { name: error.constructor.name, code: error.code, message: error.message }
      : { message: String(error) };
    return new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
  });
  app.post("/", async (c) => new Response(new Uint8Array(await GetUploadedFile(c))));
  return app;
};

// Bun's FormData serializer replaces File.type with a type derived from the file name, so the
// part is written by hand to keep the Content-Type a browser would send.
const uploadPart = (name: string, type: string, bytes: Uint8Array) => {
  const boundary = "----csvcompat8";
  const head = new TextEncoder().encode(
    `--${boundary}\r\nContent-Disposition: form-data; name="file"; filename="${name}"\r\nContent-Type: ${type}\r\n\r\n`,
  );
  const tail = new TextEncoder().encode(`\r\n--${boundary}--\r\n`);
  const body = new Uint8Array(head.length + bytes.length + tail.length);
  body.set(head, 0);
  body.set(bytes, head.length);
  body.set(tail, head.length + bytes.length);
  return {
    headers: { "content-type": `multipart/form-data; boundary=${boundary}` },
    body,
  };
};

const CSV_BYTES = new TextEncoder().encode("kode;nama\nFG-001;Melati\n");
const PDF_BYTES = new TextEncoder().encode("%PDF-1.4\n");
const ZIP_BYTES = new Uint8Array([0x50, 0x4b, 0x03, 0x04, 0x14, 0x00, 0x06, 0x00]);

describe("GetUploadedFile CSV MIME and xlsx gate", () => {
  test("accepts a .csv sent as application/vnd.ms-excel and returns its bytes (AC6)", async () => {
    const res = await detailedApp().request("/", {
      method: "POST",
      ...uploadPart("stock.csv", "application/vnd.ms-excel", CSV_BYTES),
    });
    expect(res.status).toBe(200);
    expect(new Uint8Array(await res.arrayBuffer())).toEqual(CSV_BYTES);
  });

  test("refuses a .pdf sent as application/pdf with the current 400 text (AC7)", async () => {
    const res = await detailedApp().request("/", {
      method: "POST",
      ...uploadPart("laporan.pdf", "application/pdf", PDF_BYTES),
    });
    expect(res.status).toBe(400);
    expect(await res.json()).toEqual({
      name: "BadRequestError",
      code: "BAD_REQUEST",
      message: "Format file tidak valid. Hanya .csv yang diterima",
    });
  });

  test("refuses an .xlsx renamed to stock.csv with XLSX_NOT_SUPPORTED (AC17)", async () => {
    const res = await detailedApp().request("/", {
      method: "POST",
      ...uploadPart("stock.csv", "text/csv", ZIP_BYTES),
    });
    expect(res.status).toBe(400);
    expect(await res.json()).toEqual({
      name: "BadRequestError",
      code: "XLSX_NOT_SUPPORTED",
      message: "File Excel (.xlsx) tidak didukung. Simpan sebagai CSV.",
    });
  });

  test("refuses a legacy .xls renamed to stock.csv with XLSX_NOT_SUPPORTED (T11 F-02)", async () => {
    const OLE2_HEADER = new Uint8Array([0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1, 0x00, 0x00, 0x00, 0x00]);
    const res = await detailedApp().request("/", {
      method: "POST",
      ...uploadPart("stock.csv", "text/csv", OLE2_HEADER),
    });
    expect(res.status).toBe(400);
    expect(await res.json()).toEqual({
      name: "BadRequestError",
      code: "XLSX_NOT_SUPPORTED",
      message: "File Excel (.xlsx) tidak didukung. Simpan sebagai CSV.",
    });
  });
});
