import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { useMe } from "@/features/me/use.me";

/**
 * Shell avatar (topbar + sidebar). The photo comes from `/me` because it returns a
 * presigned URL — `/auth/me` only carries the raw storage key — and photo
 * upload/delete already invalidate the `["me"]` query.
 */
export function UserAvatar({ initials, className, fallbackClassName }: {
    initials: string;
    className?: string;
    fallbackClassName?: string;
}) {
    const photo = useMe().data?.profile.photo ?? null;
    return (
        <Avatar className={className}>
            {photo && <AvatarImage src={photo} alt="Foto profil" className="object-cover" />}
            <AvatarFallback className={fallbackClassName}>{initials}</AvatarFallback>
        </Avatar>
    );
}
