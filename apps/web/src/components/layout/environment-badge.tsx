import { Badge } from "@/components/ui/badge";
import { appEnv, type AppEnv } from "@/lib/app-env";

interface EnvironmentBadgeProps {
    env?: AppEnv;
}

/** Shows the staging badge in the topbar so operators never confuse staging with production. */
export function EnvironmentBadge({ env = appEnv }: EnvironmentBadgeProps) {
    if (!env.badgeLabel) {
        return null;
    }

    return (
        <Badge
            data-env={env.name}
            className="border-transparent bg-warning text-warning-foreground font-semibold tracking-wide"
        >
            {env.badgeLabel}
        </Badge>
    );
}
