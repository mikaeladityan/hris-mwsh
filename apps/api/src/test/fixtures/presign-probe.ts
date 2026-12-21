import { S3Client } from "bun";

// A file name whose RFC 5987 header is too long for Bun 1.4.5 to sign when it is not trimmed
// (production QC attachment, 2026-12-16; docs/plans/2026-12-17-s3-presign-long-filename.md).
export const LONG_MANDARIN_FILE_NAME = "200000pcs 清单模板(货代发的, 要加产品图,打印一份纸质版随货, 发货前确认数量和包装要求) (2).pdf";

// Real Bun signer with dummy credentials: presign runs offline, so no bucket is reached.
const signer = new S3Client({
    bucket: "b",
    region: "ap-southeast-1",
    accessKeyId: "AKIAXXXXXXXX",
    secretAccessKey: "secretsecret",
    endpoint: "https://s3.example.com",
});

/** Signs a GET link with this Content-Disposition through the real Bun presign; it throws when Bun refuses the header. */
export const signWithRealBun = (contentDisposition: string): string =>
    signer.file("probe/x.pdf").presign({ method: "GET", expiresIn: 60, contentDisposition });
