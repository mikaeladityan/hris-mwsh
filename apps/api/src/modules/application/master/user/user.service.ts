import prisma from "../../../../config/prisma.js";
import { GetPagination } from "../../../../lib/utils/pagination.js";
import type { Prisma } from "@prisma/client";
import type {
    QueryMasterUserDTO,
    ResponseMasterUserDTO,
} from "./user.schema.js";

export async function listMasterUsers(
    query: QueryMasterUserDTO,
): Promise<{
    items: ResponseMasterUserDTO[];
    total: number;
    page:  number;
    take:  number;
    query: QueryMasterUserDTO;
}> {
    const { search } = query;
    const page = Number(query.page ?? 1);
    const { skip, take } = GetPagination(page, Number(query.take ?? 20));

    const where: Prisma.AccountWhereInput = {
        status: "ACTIVE",
        role: { slug: { not: "developer" }, position: { is_system: false } },
        user: { isNot: null },
        ...(search
            ? {
                  OR: [
                      { email: { contains: search, mode: "insensitive" } },
                      {
                          user: {
                              is: {
                                  first_name: {
                                      contains: search,
                                      mode: "insensitive",
                                  },
                              },
                          },
                      },
                      {
                          user: {
                              is: {
                                  last_name: {
                                      contains: search,
                                      mode: "insensitive",
                                  },
                              },
                          },
                      },
                  ],
              }
            : {}),
    };

    const accountsPromise = prisma.account.findMany({
        where,
        select: {
            id: true,
            email: true,
            user: { select: { first_name: true, last_name: true } },
        },
        orderBy: [{ user: { first_name: "asc" } }, { email: "asc" }],
        skip,
        take,
    });

    const totalPromise = prisma.account.count({ where });

    const [accounts, total] = await Promise.all([accountsPromise, totalPromise]);

    const items: ResponseMasterUserDTO[] = accounts
        .filter(
            (
                a,
            ): a is typeof a & {
                user: { first_name: string; last_name: string | null };
            } => a.user !== null,
        )
        .map((a) => ({
            id: a.id,
            email: a.email,
            first_name: a.user.first_name,
            last_name: a.user.last_name,
        }));

    return { items, total, page, take, query };
}
