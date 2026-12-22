import { useMemo, useState } from "react";
import type { Control, FieldErrors } from "react-hook-form";
import { SelectForm } from "@/components/ui/form/select";
import { useDebounce } from "@/shared/hooks";
import { PERMISSIONS } from "@/shared/permissions";
import { usePermissions } from "@/features/auth/use.permissions";
import { SETTINGS_PICKER_TAKE } from "@/features/settings/settings-keys";
import { useScopeTargets } from "@/features/settings/scope-target/use.scope-target";
import { SCOPE_LEVEL_LABELS } from "../parameter.labels";
import type { ScopeLevel } from "../parameter-value";
import type { VersionFormValues } from "../version-form.schema";

interface Props {
    control: Control<VersionFormValues>;
    errors: FieldErrors<VersionFormValues>;
    levels: ScopeLevel[];
    level: ScopeLevel;
    /** The target of an edited version, so its name shows before the search list loads. */
    current?: { id: string; name: string };
    onLevelChange: () => void;
}

/** Level, then Target. The target list is a server search of the level (`ui.md` → Version form). */
export function VersionScopeFields({ control, errors, levels, level, current, onLevelChange }: Props) {
    const { has } = usePermissions();
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const needsTarget = level !== "global";
    const targets = useScopeTargets({ level, ...(term ? { search: term } : {}) }, needsTarget && has(PERMISSIONS.settings.read));

    const options = useMemo(() => {
        const loaded = (targets.data?.pages ?? []).flatMap((page) =>
            page.items.map((item) => ({
                value: item.id,
                label: item.name,
                ...(item.company_name ? { description: item.company_name } : {}),
            })),
        );
        if (current && !loaded.some((option) => option.value === current.id)) loaded.unshift({ value: current.id, label: current.name });
        return loaded;
    }, [targets.data, current]);

    return (
        <div className="grid gap-4 sm:grid-cols-2">
            <SelectForm
                name="scope_level"
                control={control}
                label="Level"
                required
                options={levels.map((value) => ({ value, label: SCOPE_LEVEL_LABELS[value] }))}
                error={errors.scope_level}
                onValueChange={onLevelChange}
            />
            {needsTarget && (
                <SelectForm
                    name="scope_id"
                    control={control}
                    label="Target"
                    required
                    canSearching
                    placeholder="Pilih target"
                    options={options}
                    isLoading={targets.isLoading}
                    error={errors.scope_id}
                    onSearchChange={setSearch}
                    description={targets.hasNextPage ? `Hanya ${SETTINGS_PICKER_TAKE} pertama yang tampil. Ketik untuk mempersempit.` : undefined}
                />
            )}
        </div>
    );
}
