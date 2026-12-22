# Me — image upload flow

Status: implemented (own profile, photo, signature, JPEG and PNG output); planned (WebP image storage, `docs/plans/2026-12-22-image-webp.md`)
Scope: the delta for `image-webp`. Other `me` flows are in the legacy doc
`apps/api/docs/application/me/README.md`.

## Approach

One approach. Keep `reencode` in `apps/api/internal/modules/me/reencode.go`. Replace the two
output encoders (JPEG for the photo, PNG for the signature) with the WebP encoder
`github.com/kolesa-team/go-webp/v2`. The decode, the type checks, the limits, the EXIF
orientation, and the fit do not change. Reason: this is the smallest change to the upload
security surface (S19), and the user asked to keep the code in `me`.

There is no screen, no endpoint change, no table change, and no OpenAPI change. So this change
writes no `ui.md`, `api.md`, or `data.md`.

## Pipeline of one upload

```mermaid
flowchart TD
    A[Multipart body, field file] --> B[checkImage: declared type = magic bytes]
    B --> C[imageConfig: header only, decode budget]
    C --> D[decode slot: decode pixels and fit to 512 or 800]
    D --> E{JPEG source?}
    E -->|yes| F[apply EXIF orientation]
    E -->|no| G
    F --> G{output format}
    G -->|photo| H[flatten on white, encode lossy WebP quality 80]
    G -->|signature| I[encode lossless WebP with alpha]
    H --> J[put object: key ext webp, type image/webp]
    I --> J
    J --> K[write row, delete old object]
```

Steps A to F are implemented and do not change. Steps G to I are implemented with JPEG and PNG
output today. Their WebP output is planned.

## Changes

| Part | Today (implemented) | After (planned) |
|---|---|---|
| `outputFormat` for the photo (`formatJPEG`) | `image/jpeg`, `jpg` | lossy WebP: `image/webp`, `webp` |
| `outputFormat` for the signature (`formatPNG`) | `image/png`, `png` | lossless WebP: `image/webp`, `webp` |
| Photo encode | `jpeg.Encode` quality 80 on a white background | WebP lossy `Quality` 80 on the same white background |
| Signature encode | `png.Encoder` best compression | WebP lossless, library default level, alpha kept |
| Constant `jpegQuality` | 80 | renamed to a WebP quality constant with the same value (BR6) |
| Object key | `accounts/<id>/<random>.jpg`, `signatures/<id>/<random>.png` | same prefixes, extension `webp` |
| Existing objects | JPEG or PNG | unchanged (BR9) |

## Failure and order

| Case | Result | Rule |
|---|---|---|
| The encoder returns an error | `errImageCorrupt` → 500 `IMAGE_PROCESS_ERROR`; no object, the row and the old object stay | `upload.go` `readImage` |
| Storage `Put` fails | 502 `S3_UPLOAD_ERROR`; the old row stays | `service.go` `putObject` |
| The row write fails | The new object is deleted | `profile.go` `uploadPhoto` |
| The old object delete fails | Logged; the request still answers 200 | `service.go` `deleteObject` |

The order stays: checks → encode → put the object → write the row → delete the old object (D03).

## Bounds (C01)

- The encoder input is the fitted image: 512 or 800 pixels or less per side. A 40-million-pixel
  source never reaches the encoder.
- The decode slot (2 at once) covers decode and fit. The encode runs after the release, as the
  JPEG and PNG encode run today. The plan names this order in a test of the encoder input size (AB5).

## Dependency (S08, G15)

- Add `github.com/kolesa-team/go-webp/v2` to `apps/api/go.mod` only. It requires Go 1.27 (the repo
  uses `go 1.27.5`). `golang.org/x/sys` moves from indirect to direct only if the module needs it.
- Run `bun run --cwd apps/api vulncheck`. Record the encoder and the result in a security evidence
  file `docs/reviews/<date>-image-webp-security.md` (BR10).
- The plan task checks the CI runner and the deploy target architecture (amd64 or arm64). The
  library has assembly for both and a `-tags purego` build with the same output.

## Cross-module

`auth` and `user` presign the photo key. They read only the key and do not depend on the extension.
No change.
