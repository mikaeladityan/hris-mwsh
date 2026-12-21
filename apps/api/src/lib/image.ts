import sharp from "sharp";
import { ImageProcessError } from "./errors.js";

type ToWebpOptions = {
    maxSize?: number;
    quality?: number;
};

export async function toWebp(
    buffer: Buffer,
    { maxSize = 512, quality = 80 }: ToWebpOptions = {},
): Promise<Buffer> {
    try {
        return await sharp(buffer)
            .rotate()
            .resize(maxSize, maxSize, { fit: "inside", withoutEnlargement: true })
            .webp({ quality })
            .toBuffer();
    } catch {
        throw new ImageProcessError();
    }
}
