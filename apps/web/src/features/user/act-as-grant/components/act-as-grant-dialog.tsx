import { useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { UserRoundCog } from "lucide-react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { MultiSelectForm, type Option } from "@/components/ui/form/multi.select";
import { flattenTree } from "@/features/rbac/division/division-tree";
import { useDivisionTree } from "@/features/rbac/division/use.division";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { RequestActAsGrantSchema, type RequestActAsGrantFormValues as RequestActAsGrantDTO } from "@hris/shared/user/act-as-grant.schema";
import { useActAsGrant, useActionActAsGrant, useFormActAsGrant } from "../use.act-as-grant";

type Props = {
    user: { id: string; email: string | null; profile: { first_name: string; last_name: string | null } };
    open: boolean;
    onClose: () => void;
};

const EMPTY: RequestActAsGrantDTO = { division_ids: [] };
const HIDDEN_DIVISION_MESSAGE = "Divisi yang dipilih tidak tersedia. Pilih divisi lain.";

export function ActAsGrantDialog({ user, open, onClose }: Props) {
    const name = `${user.profile.first_name}${user.profile.last_name ? ` ${user.profile.last_name}` : ""}`;
    const grant = useActAsGrant(open ? user.id : undefined);
    const noGrant = grant.error instanceof ApiClientError && grant.error.status === 404;
    // A 404 is the newest answer: a grant still in the query cache is older and no longer exists.
    const grantData = noGrant ? undefined : grant.data;
    const { tree, isLoading: divisionsLoading } = useDivisionTree();
    const { save } = useFormActAsGrant(user.id);
    const { revoke } = useActionActAsGrant(user.id);
    const setError = useSetAtom(errorAtom);
    const [revokeOpen, setRevokeOpen] = useState(false);
    const form = useForm<RequestActAsGrantDTO>({
        resolver: zodResolver(RequestActAsGrantSchema),
        defaultValues: EMPTY,
    });

    // A missing grant (404) is an empty selection. The form follows the loaded grant (accepted effect, FT05).
    useEffect(() => {
        if (open) form.reset(grantData ? { division_ids: grantData.division_ids } : EMPTY);
    }, [open, grantData, form]);

    // The Divisions the grant already holds stay selectable, even when the tree no longer lists them.
    const options = useMemo<Option[]>(() => {
        const listed = flattenTree(tree).map((division) => ({
            value: division.id,
            label: division.name,
            description: division.path.length > 1 ? division.path.slice(0, -1).join(" › ") : undefined,
        }));
        const carried = (grantData?.divisions ?? [])
            .filter((division) => !listed.some((option) => option.value === division.id))
            .map((division) => ({ value: division.id, label: division.name }));
        return [...listed, ...carried];
    }, [tree, grantData]);

    const loadingGrant = grant.isLoading;
    const hasGrant = Boolean(grantData);
    // Only a 404 means "no grant". Any other failure must not look like an empty grant: Simpan would replace it unseen.
    const loadFailed = !loadingGrant && Boolean(grant.error) && !noGrant;

    const onSubmit = async (values: RequestActAsGrantDTO) => {
        try {
            await save.mutateAsync(values);
            onClose();
        } catch (error) {
            if (apiErrorCode(error) === "DIVISION_HIDDEN") {
                form.setError("division_ids", { type: "server", message: HIDDEN_DIVISION_MESSAGE });
                return;
            }
            if (handleApiFormError(error, form.setError)) return;
            setError({ message: error instanceof Error ? error.message : "Hak act-as gagal disimpan. Coba lagi." });
        }
    };

    // ConfirmDialog keeps itself open when this throws, so the user can retry.
    const onRevoke = async () => {
        try {
            await revoke.mutateAsync();
        } catch (error) {
            setError({ message: error instanceof Error ? error.message : "Hak act-as gagal dicabut. Coba lagi." });
            throw error;
        }
        onClose();
    };

    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader className="flex flex-row items-center gap-3">
                    <div className="rounded-md bg-primary/10 p-2.5">
                        <UserRoundCog className="size-5 text-primary" aria-hidden />
                    </div>
                    <div className="flex flex-col gap-1">
                        <DialogTitle className="text-base font-bold text-foreground">Atur act-as — {name}</DialogTitle>
                        <DialogDescription className="text-[11px] text-muted-foreground">
                            Akun ini dapat bekerja sebagai akun lain di divisi yang dipilih dan sub-divisinya.
                        </DialogDescription>
                    </div>
                </DialogHeader>
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
                    {loadingGrant ? (
                        <Skeleton data-testid="act-as-grant-skeleton" className="h-9 w-full" />
                    ) : loadFailed ? (
                        <Alert variant="destructive">
                            <AlertTitle>Hak act-as tidak dapat dimuat</AlertTitle>
                            <AlertDescription>Tutup dialog ini, lalu buka lagi.</AlertDescription>
                        </Alert>
                    ) : (
                        <MultiSelectForm
                            name="division_ids"
                            label="Divisi"
                            placeholder="Pilih divisi"
                            description="Sub-divisi dari divisi yang dipilih ikut diizinkan."
                            options={options}
                            isLoading={divisionsLoading}
                            error={form.formState.errors.division_ids}
                            required
                        />
                    )}
                    <DialogFooter className="gap-2 sm:gap-2">
                        <Button type="button" variant="outline" onClick={onClose}>
                            Batal
                        </Button>
                        {hasGrant ? (
                            <Button type="button" variant="destructive" disabled={loadFailed} onClick={() => setRevokeOpen(true)}>
                                Cabut hak
                            </Button>
                        ) : null}
                        <Button type="submit" variant="success" disabled={loadingGrant || loadFailed || save.isPending}>
                            {save.isPending ? "Menyimpan..." : "Simpan"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
            <ConfirmDialog
                open={revokeOpen}
                onOpenChange={setRevokeOpen}
                title={`Cabut hak act-as ${name}?`}
                description="Sesi act-as yang sedang berjalan berakhir pada permintaan berikutnya."
                confirmLabel="Cabut hak"
                variant="destructive"
                isPending={revoke.isPending}
                onConfirm={onRevoke}
            />
        </Dialog>
    );
}
