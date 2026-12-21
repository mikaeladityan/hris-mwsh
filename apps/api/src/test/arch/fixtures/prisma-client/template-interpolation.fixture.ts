// Fixture for A06 (CA-F1): a client created inside a template interpolation must be found.
declare class PrismaClient {
    constructor(options: { adapter: unknown });
}
declare const adapter: unknown;
export const label = `client: ${String(new PrismaClient({ adapter }))}`;
