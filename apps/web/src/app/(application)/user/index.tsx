import { createFileRoute } from "@tanstack/react-router";
import { parseListSearch } from "@/lib/list-search";
import { QueryUserSchema } from "@/features/user/user.schema";
import { UserManagementPage } from "@/features/user/components";
import { prefetchUserManagement, requireUserManagementAccess } from "@/features/user/user-access";

export const Route = createFileRoute("/(application)/user/")({
    validateSearch: (search) => parseListSearch(QueryUserSchema, search),
    loaderDeps: ({ search }) => ({ search }),
    loader: ({ context, deps }) => prefetchUserManagement(context, deps.search),
    beforeLoad: ({ context }) => requireUserManagementAccess(context),
    component: UserManagementPage,
});
