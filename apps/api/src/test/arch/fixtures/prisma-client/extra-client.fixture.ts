// Fixture for the A06 gate test: a third client outside src/config/prisma.ts. Never imported by product code.
import { PrismaClient } from "@prisma/client";

export const extraClient = new PrismaClient({});
