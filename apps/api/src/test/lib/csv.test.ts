import { describe, expect, test } from "bun:test";
import { parse } from "csv-parse/sync";
import { BadRequestError } from "../../lib/errors.js";
import { CsvRecordLimitError, DecodeCsv, DetectCsvDelimiter, ParseCSV, TrackCsvSourceRows } from "../../lib/csv.js";

function captureError(run: () => unknown): unknown {
    try {
        run();
    } catch (error) {
        return error;
    }
    throw new Error("expected the call to throw");
}

// S22: the `maxRecords` option stops the parse one record above the cap, so a file inside the byte limit never builds
// millions of row arrays (item stock import F1).
describe("ParseCSV maxRecords option", () => {
    test("accepts a file with exactly maxRecords records", () => {
        const rows = ParseCSV(Buffer.from("SKU,QTY\nA,1\nB,2\n"), undefined, { maxRecords: 3 });

        expect(rows).toEqual([["SKU", "QTY"], ["A", "1"], ["B", "2"]]);
    });

    test("throws CsvRecordLimitError for one record above maxRecords", () => {
        expect(() => ParseCSV(Buffer.from("SKU,QTY\nA,1\nB,2\nC,3\n"), undefined, { maxRecords: 3 })).toThrow(CsvRecordLimitError);
    });

    test("stops reading at the record above the cap and does not visit the rest of the file", () => {
        const file = Buffer.from(`SKU,QTY\n${",\n".repeat(100_000)}`);
        let visited = 0;

        expect(() => ParseCSV(file, () => { visited += 1; }, { maxRecords: 10 })).toThrow(CsvRecordLimitError);
        expect(visited).toBeLessThanOrEqual(11);
    });

    test("does not count blank and whitespace-only lines", () => {
        const rows = ParseCSV(Buffer.from("SKU,QTY\n\n\nA,1\n   \n\nB,2\n"), undefined, { maxRecords: 3 });

        expect(rows).toHaveLength(3);
    });

    test("keeps the old behavior when the option is absent", () => {
        const rows = ParseCSV(Buffer.from(`SKU,QTY\n${"A,1\n".repeat(1_000)}`));

        expect(rows).toHaveLength(1_001);
    });
});

function utf16leWithBom(text: string): Buffer {
    return Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from(text, "utf16le")]);
}

describe("ParseCSV delimiter option", () => {
    test("reads a semicolon file when the delimiter option is a semicolon", () => {
        const rows = ParseCSV(Buffer.from("SKU;QTY\nFG-A;2,5\nFG-B;3\n"), undefined, { delimiter: ";" });

        expect(rows).toEqual([["SKU", "QTY"], ["FG-A", "2,5"], ["FG-B", "3"]]);
    });

    test("detects the semicolon from the header record when the option is absent (ADR 0024 §8 item 3)", () => {
        const rows = ParseCSV(Buffer.from("SKU;QTY\nFG-A;1\n"));

        expect(rows).toEqual([["SKU", "QTY"], ["FG-A", "1"]]);
    });

    test("keeps a quoted semicolon inside one cell of a semicolon file", () => {
        const rows = ParseCSV(Buffer.from('SKU;QTY\n"FG;A";1\n'), undefined, { delimiter: ";" });

        expect(rows).toEqual([["SKU", "QTY"], ["FG;A", "1"]]);
    });

    test("refuses a comma file with an unquoted comma decimal", () => {
        expect(() => ParseCSV(Buffer.from("SKU,QTY\nFG-A,2,5\n"))).toThrow();
    });

    test("accepts a comma decimal in quotes in a comma file", () => {
        const rows = ParseCSV(Buffer.from('SKU,QTY\nFG-A,"2,5"\n'));

        expect(rows).toEqual([["SKU", "QTY"], ["FG-A", "2,5"]]);
    });

    test("reports source rows with a semicolon delimiter", () => {
        const sourceRows: number[] = [];
        ParseCSV(Buffer.from("SKU;QTY\n\nFG-A;1\nFG-B;2\n"), (_cells, sourceRow) => sourceRows.push(sourceRow), {
            delimiter: ";",
        });

        expect(sourceRows).toEqual([1, 3, 4]);
    });

    test("reads a UTF16LE semicolon file", () => {
        const rows = ParseCSV(utf16leWithBom("SKU;QTY\r\nFG-A;7\r\n"), undefined, { delimiter: ";" });

        expect(rows).toEqual([["SKU", "QTY"], ["FG-A", "7"]]);
    });
});

// ADR 0024 §1: the decode never throws and never leaves a BOM in the text.
describe("DecodeCsv (ADR 0024 §1; AC90)", () => {
    test("reads UTF-16 LE with a BOM and drops the BOM", () => {
        expect(DecodeCsv(utf16leWithBom("SKU;QTY\r\nÑ-9;1\r\n"))).toBe("SKU;QTY\r\nÑ-9;1\r\n");
    });

    test("reads UTF-8 with a BOM and drops the BOM", () => {
        const buffer = Buffer.concat([Buffer.from([0xef, 0xbb, 0xbf]), Buffer.from("SKU;QTY\nÑ-9;1\n", "utf8")]);

        expect(DecodeCsv(buffer)).toBe("SKU;QTY\nÑ-9;1\n");
    });

    test("reads UTF-8 without a BOM", () => {
        expect(DecodeCsv(Buffer.from("SKU;QTY\nÑ-9;1\n", "utf8"))).toBe("SKU;QTY\nÑ-9;1\n");
    });

    test("reads Windows-1252 when the bytes are not valid UTF-8 (the byte 0xD1 is Ñ)", () => {
        const buffer = Buffer.concat([Buffer.from("SKU;QTY\n"), Buffer.from([0xd1]), Buffer.from("-9;1\n")]);

        expect(DecodeCsv(buffer)).toBe("SKU;QTY\nÑ-9;1\n");
    });

    test("never throws for invalid UTF-8, a lone UTF-8 lead byte, or random bytes", () => {
        const inputs = [Buffer.from([0xc3]), Buffer.from([0xff, 0xff, 0x80, 0x81]), Buffer.from([0xe2, 0x82]), Buffer.alloc(0)];

        for (const input of inputs) expect(() => DecodeCsv(input)).not.toThrow();
        expect(DecodeCsv(Buffer.alloc(0))).toBe("");
    });
});

describe("DetectCsvDelimiter (ADR 0024 §2; AC93)", () => {
    test("returns the comma for a comma header", () => {
        expect(DetectCsvDelimiter("SKU,QTY\nFG-A,1\n")).toBe(",");
    });

    test("returns the semicolon for a semicolon header", () => {
        expect(DetectCsvDelimiter("SKU;QTY\nFG-A;1\n")).toBe(";");
    });

    test("the semicolon wins when it occurs more often than the comma", () => {
        expect(DetectCsvDelimiter("SKU;QTY;NOTE,X\n")).toBe(";");
    });

    test("a tie reads as a comma file", () => {
        expect(DetectCsvDelimiter("SKU,QTY;NOTE\n")).toBe(",");
    });

    test("no delimiter reads as a comma file", () => {
        expect(DetectCsvDelimiter("SKU|QTY\nFG-A|1\n")).toBe(",");
        expect(DetectCsvDelimiter("")).toBe(",");
    });

    test("ignores a delimiter inside quotes", () => {
        expect(DetectCsvDelimiter('"A,B,C";QTY\n')).toBe(";");
        expect(DetectCsvDelimiter('"SKU;X",QTY\n')).toBe(",");
        expect(DetectCsvDelimiter('"SKU,A,B,C";QTY\n')).toBe(";");
    });

    test("ignores a delimiter that appears only on a data line", () => {
        expect(DetectCsvDelimiter("SKU,QTY\nFG-A;1;2;3\n")).toBe(",");
    });

    test("a quoted header cell with a line break keeps the header record open until the quote closes", () => {
        expect(DetectCsvDelimiter('"SKU\n",QTY\nFG-A;1;2\n')).toBe(",");
    });

    test.each(["\n", "\r\n"])("skips blank first lines with %j newlines", (newline) => {
        const csv = ["", "   ", "SKU;QTY", "FG-A;1"].join(newline);

        expect(DetectCsvDelimiter(csv)).toBe(";");
    });

    test("reads the header of a Windows-1252 file after the decode", () => {
        const buffer = Buffer.concat([Buffer.from("SKU;QTY\n"), Buffer.from([0xd1]), Buffer.from("-9;1\n")]);

        expect(DetectCsvDelimiter(DecodeCsv(buffer))).toBe(";");
    });
});

describe("ParseCSV", () => {
    test.each(["\n", "\r\n"])("preserves source lines across blank records with %j delimiters", (newline) => {
        const csv = ["SKU,ONLINE", "", "FG-A,5", "  ", "FG-B,0"].join(newline);
        const sourceRows: number[] = [];
        const rows = ParseCSV(Buffer.from(csv), (_cells, sourceRow) => sourceRows.push(sourceRow));

        expect(rows).toEqual([["SKU", "ONLINE"], ["FG-A", "5"], ["FG-B", "0"]]);
        expect(sourceRows).toEqual([1, 3, 5]);
    });

    test.each(["\n", "\r\n"])("reports quoted multiline and subsequent record starts with %j delimiters", (newline) => {
        const sourceRows: number[] = [];
        ParseCSV(Buffer.from('\nSKU,ONLINE\n\n"FG\nA",5\nFG-B,6\n'.replaceAll("\n", newline)),
            (_cells, sourceRow) => sourceRows.push(sourceRow));

        expect(sourceRows).toEqual([2, 4, 6]);
    });

    test("preserves source rows for BOM-detected UTF16LE CSV", () => {
        const sourceRows: number[] = [];
        const csv = 'CODE,QTY\r\n\r\n"ĊčUNKNOWN\r\nFG",12\r\nUNKNOWN-FG,0\r\n';
        const buffer = Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from(csv, "utf16le")]);
        const rows = ParseCSV(buffer, (_cells, sourceRow) => sourceRows.push(sourceRow));

        expect(rows[1]).toEqual(["ĊčUNKNOWN\r\nFG", "12"]);
        expect(sourceRows).toEqual([1, 3, 5]);
    });

    test("rejects a record larger than the parser safety limit", () => {
        const oversizedRecord = `CODE,QTY\n${"A".repeat(100 * 1024 + 1)},1`;

        expect(() => ParseCSV(Buffer.from(oversizedRecord))).toThrow();
    });

    test("reads a semicolon header and its data row as columns", () => {
        const rows = ParseCSV(Buffer.from("CODE;NAME;GENDER;SIZE\nA001;Kopi;UNISEX;100"));

        expect(rows).toEqual([["CODE", "NAME", "GENDER", "SIZE"], ["A001", "Kopi", "UNISEX", "100"]]);
    });

    test("reads a comma header and its data row as columns", () => {
        const rows = ParseCSV(Buffer.from("CODE,NAME,GENDER,SIZE\nA001,Kopi,UNISEX,100"));

        expect(rows).toEqual([["CODE", "NAME", "GENDER", "SIZE"], ["A001", "Kopi", "UNISEX", "100"]]);
    });

    test("keeps an unquoted comma inside a semicolon file as text", () => {
        const rows = ParseCSV(Buffer.from("CODE;NAME\nA001;Kopi, Susu"));

        expect(rows[1]).toEqual(["A001", "Kopi, Susu"]);
    });

    test("reads a Windows-1252 byte 0xD1 as Ñ", () => {
        const buffer = Buffer.concat([Buffer.from("CODE;NAME\nA001;Kopi "), Buffer.from([0xd1])]);

        expect(ParseCSV(buffer)[1]).toEqual(["A001", "Kopi Ñ"]);
    });

    test("reads a UTF-8 file with BOM and leaves no BOM in the first header", () => {
        const buffer = Buffer.concat([Buffer.from([0xef, 0xbb, 0xbf]), Buffer.from("CODE;NAME\nA001;Kopi Ñ", "utf8")]);
        const rows = ParseCSV(buffer);

        expect(rows[0]?.[0]).toBe("CODE");
        expect(rows[1]).toEqual(["A001", "Kopi Ñ"]);
    });

    test("keeps a quoted multiline header cell in one header record", () => {
        const rows = ParseCSV(Buffer.from('"CODE\nLINE,X";NAME\nA001;Kopi'));

        expect(rows).toEqual([["CODE\nLINE,X", "NAME"], ["A001", "Kopi"]]);
    });

    test("skips empty and space-only lines before the header and keeps source rows", () => {
        const sourceRows: number[] = [];
        const rows = ParseCSV(Buffer.from("\n  \r\n\nCODE;NAME\nA001;Kopi"),
            (_cells, sourceRow) => sourceRows.push(sourceRow));

        expect(rows).toEqual([["CODE", "NAME"], ["A001", "Kopi"]]);
        expect(sourceRows).toEqual([4, 5]);
    });

    test("picks the comma when the header has one comma and one semicolon", () => {
        const rows = ParseCSV(Buffer.from("CODE,NAME;SIZE\nA001,Kopi;100"));

        expect(rows).toEqual([["CODE", "NAME;SIZE"], ["A001", "Kopi;100"]]);
    });

    test("refuses a Windows-1252 record of 40,000 euro signs as a 400 error", () => {
        const buffer = Buffer.concat([Buffer.from("CODE;NAME\nA001;"), Buffer.alloc(40_000, 0x80)]);
        const error = captureError(() => ParseCSV(buffer));

        expect(error).toBeInstanceOf(BadRequestError);
        expect(error).toMatchObject({ statusCode: 400, code: "INVALID_CSV_FORMAT" });
    });

    test("refuses a row with more columns than the header as a 400 error", () => {
        const error = captureError(() => ParseCSV(Buffer.from("CODE,NAME\nA001,Kopi,EXTRA")));

        expect(error).toBeInstanceOf(BadRequestError);
        expect(error).toMatchObject({ statusCode: 400, code: "INVALID_CSV_FORMAT" });
    });
});

describe("TrackCsvSourceRows", () => {
    test("returns the physical start line of each record across blank lines, CRLF, and a quoted multiline record", () => {
        const buffer = Buffer.from('SKU,ONLINE\r\n\r\nFG-A,5\r\n\r\n"FG\nB",6\r\nFG-C,7');
        const sourceRowOf = TrackCsvSourceRows(buffer);
        const sourceRows: number[] = [];
        parse(buffer, {
            skip_empty_lines: true,
            on_record: (cells: string[], info) => {
                sourceRows.push(sourceRowOf(info));
                return cells;
            },
        });

        expect(sourceRows).toEqual([1, 3, 5, 7]);
    });
});

describe("DecodeCsv and DetectCsvDelimiter", () => {
    test("decodes UTF-16LE with BOM and removes the BOM", () => {
        const buffer = Buffer.concat([Buffer.from([0xff, 0xfe]), Buffer.from("CODE;NAME", "utf16le")]);

        expect(DecodeCsv(buffer)).toBe("CODE;NAME");
    });

    test("decodes invalid UTF-8 as Windows-1252", () => {
        expect(DecodeCsv(Buffer.from([0x4b, 0x6f, 0x70, 0x69, 0x20, 0xd1]))).toBe("Kopi Ñ");
    });

    test("ignores separators inside quoted header cells", () => {
        expect(DetectCsvDelimiter('"A;B",C\nX,Y')).toBe(",");
        expect(DetectCsvDelimiter('"A,B";C;D\nX;Y;Z')).toBe(";");
    });
});
