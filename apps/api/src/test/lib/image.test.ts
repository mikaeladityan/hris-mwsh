import { describe, test, expect } from "bun:test";
import sharp from "sharp";
import { toWebp } from "../../lib/image.js";
import { ImageProcessError } from "../../lib/errors.js";

async function makeJpeg(width = 100, height = 100): Promise<Buffer> {
    return sharp({
        create: { width, height, channels: 3, background: { r: 200, g: 100, b: 50 } },
    })
        .jpeg()
        .toBuffer();
}

describe("toWebp", () => {
    test("converts JPEG buffer to WebP format", async () => {
        const input = await makeJpeg();
        const output = await toWebp(input);
        const meta = await sharp(output).metadata();
        expect(meta.format).toBe("webp");
    });

    test("output dimension does not exceed maxSize", async () => {
        const input = await makeJpeg(800, 600);
        const output = await toWebp(input, { maxSize: 200 });
        const meta = await sharp(output).metadata();
        expect(Math.max(meta.width!, meta.height!)).toBeLessThanOrEqual(200);
    });

    test("small image is not upscaled beyond its original size", async () => {
        const input = await makeJpeg(50, 50);
        const output = await toWebp(input, { maxSize: 512 });
        const meta = await sharp(output).metadata();
        expect(meta.width).toBe(50);
        expect(meta.height).toBe(50);
    });

    test("throws ImageProcessError on invalid buffer", async () => {
        const bad = Buffer.from("not-an-image");
        await expect(toWebp(bad)).rejects.toThrow(ImageProcessError);
    });
});

describe("toWebp alpha channel", () => {
    test("keeps transparency for a transparent PNG signature", async () => {
        const png = await sharp({
            create: { width: 40, height: 20, channels: 4, background: { r: 0, g: 0, b: 0, alpha: 0 } },
        }).png().toBuffer();

        const webp = await toWebp(png, { maxSize: 800, quality: 90 });
        const meta = await sharp(webp).metadata();

        expect(meta.format).toBe("webp");
        expect(meta.hasAlpha).toBe(true);
    });
});
