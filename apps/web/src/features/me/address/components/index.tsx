import { useState } from "react";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { MapPin, Plus, Pencil, Trash2, Home, Loader2, Save, Star } from "lucide-react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Card, CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { CheckboxForm } from "@/components/ui/form/checkbox";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { usePageTitle } from "@/components/providers/page-title";
import { useMeAddress, useFormMeAddress } from "../use.address";
import { RequestAddressSchema as RequestCreateAddressSchema } from "@hris/shared/me/address/address.schema";
import type { RequestAddressFormValues as RequestCreateAddressDTO } from "@hris/shared/me/address/address.schema";
import type { AddressDTO } from "../address.schema";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";
import { employeeCards } from "@/features/me/components/account-page";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import type { FieldValues, UseFormSetError } from "react-hook-form";

/** `compact` is the employee shell (BR65): its page head shows the title, and the cards take the look of its screens. */
export function MeAddressListPage({ compact = false }: { compact?: boolean } = {}) {
    usePageTitle("Alamat");
    const { data, isLoading } = useMeAddress();
    const { remove, setDefault } = useFormMeAddress();
    const [dialogOpen, setDialogOpen] = useState(false);
    const [editingAddress, setEditingAddress] = useState<AddressDTO | null>(null);

    if (isLoading || !data)
        return (
            <div className="flex w-full flex-col gap-6">
                <Skeleton className="h-8 w-48" />
                <Skeleton className="h-28 w-full rounded-md" />
                <Skeleton className="h-28 w-full rounded-md" />
            </div>
        );

    return (
        <div className={cn("flex w-full flex-col gap-6", compact && employeeCards)}>
            <div className={cn("flex items-center", compact ? "justify-end" : "justify-between")}>
                {!compact && (
                    <h1 className="text-2xl md:text-[28px] font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent">
                        Daftar Alamat
                    </h1>
                )}
                <Button
                    size="sm"
                    onClick={() => {
                        setEditingAddress(null);
                        setDialogOpen(true);
                    }}
                    className={cn("font-bold bg-primary hover:bg-primary/90 text-primary-foreground shadow-none", compact && "h-12 w-full text-base")}
                >
                    <Plus className="w-4 h-4 mr-2" /> Tambah Alamat
                </Button>
            </div>

            <div className="grid grid-cols-1 gap-4">
                {data.length === 0 ? (
                    <Card className="border-border rounded-md shadow-none">
                        <CardContent className="flex flex-col items-center justify-center p-12 text-muted-foreground">
                            <MapPin className="w-12 h-12 mb-4 opacity-20" />
                            <p className="text-center">Belum ada alamat yang terdaftar</p>
                        </CardContent>
                    </Card>
                ) : (
                    data.map((address) => (
                        <Card
                            key={address.id}
                            className={`border-border rounded-md shadow-none ${address.is_default ? "border-primary/30 bg-primary/5" : ""}`}
                        >
                            <CardContent className="p-5 flex justify-between items-start gap-4">
                                <div className="flex gap-3">
                                    <div
                                        className={`p-2 rounded-md ${address.is_default ? "bg-primary/20 text-primary" : "bg-muted text-muted-foreground"}`}
                                    >
                                        <Home className="w-5 h-5" />
                                    </div>
                                    <div>
                                        <div className="flex items-center gap-2 mb-1">
                                            <h3 className="font-bold text-foreground">
                                                {address.label}
                                            </h3>
                                            {address.is_default && (
                                                <span className="rounded-full px-2 py-0.5 text-[9px] font-black border uppercase tracking-widest bg-primary text-primary-foreground border-primary">
                                                    Utama
                                                </span>
                                            )}
                                        </div>
                                        <p className="text-sm text-muted-foreground">
                                            {address.street}
                                        </p>
                                        <p className="text-xs text-muted-foreground mt-1">
                                            {address.city}, {address.province}
                                            {address.postal_code && ` ${address.postal_code}`}
                                        </p>
                                    </div>
                                </div>
                                <div className="flex gap-2">
                                    {!address.is_default && (
                                        <Tooltip>
                                            <TooltipTrigger asChild>
                                                <Button
                                                    variant="outline"
                                                    size="sm"
                                                    className="h-8 w-8 p-0 border-warning/25 text-warning hover:bg-warning/10"
                                                    aria-label="Jadikan alamat utama"
                                                    disabled={setDefault.isPending}
                                                    onClick={() => setDefault.mutate(address.id)}
                                                >
                                                    <Star className="w-4 h-4" />
                                                </Button>
                                            </TooltipTrigger>
                                            <TooltipContent side="top">Jadikan alamat utama</TooltipContent>
                                        </Tooltip>
                                    )}
                                    <Button
                                        variant="outline"
                                        size="sm"
                                        className="h-8 w-8 p-0 border-info/25 text-info hover:bg-info/10"
                                        aria-label="Ubah alamat"
                                        onClick={() => {
                                            setEditingAddress(address);
                                            setDialogOpen(true);
                                        }}
                                    >
                                        <Pencil className="w-4 h-4" />
                                    </Button>
                                    <ConfirmDialog
                                        trigger={
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                className="h-8 w-8 p-0 border-destructive/25 text-destructive hover:bg-destructive/10"
                                                aria-label="Hapus alamat"
                                                disabled={remove.isPending}
                                            >
                                                <Trash2 className="w-4 h-4" />
                                            </Button>
                                        }
                                        title="Hapus Alamat"
                                        description="Alamat ini akan dihapus permanen. Tindakan tidak bisa dibatalkan."
                                        confirmLabel="Hapus"
                                        variant="destructive"
                                        isPending={remove.isPending}
                                        onConfirm={() => remove.mutate(address.id)}
                                    />
                                </div>
                            </CardContent>
                        </Card>
                    ))
                )}
            </div>

            <AddressDialog
                open={dialogOpen}
                onOpenChange={setDialogOpen}
                address={editingAddress}
                compact={compact}
            />
        </div>
    );
}

function AddressDialog({
    open,
    onOpenChange,
    address,
    compact,
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    address: AddressDTO | null;
    compact: boolean;
}) {
    const setErr = useSetAtom(errorAtom);
    const { create, update } = useFormMeAddress();
    const isEdit = !!address;

    const form = useForm<RequestCreateAddressDTO>({
        resolver: zodResolver(RequestCreateAddressSchema),
        values: address
            ? {
                  label: address.label,
                  street: address.street,
                  city: address.city,
                  province: address.province,
                  postal_code: address.postal_code || "",
                  is_default: address.is_default,
              }
            : {
                  label: "",
                  street: "",
                  city: "",
                  province: "",
                  postal_code: "",
                  is_default: false,
              },
    });

    const onSubmit = async (data: RequestCreateAddressDTO) => {
        try {
            if (isEdit && address) {
                await update.mutateAsync({ id: address.id, body: data });
            } else {
                await create.mutateAsync(data);
            }
            onOpenChange(false);
        } catch (error) {
            reportFormError(error, form.setError, setErr);
        }
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="max-w-lg">
                <DialogHeader className="flex flex-row items-center gap-3">
                    <div className="p-2.5 bg-primary/10 rounded-md">
                        <MapPin className="w-5 h-5 text-primary" />
                    </div>
                    <div>
                        <DialogTitle className="text-base font-bold text-foreground">
                            {isEdit ? "Edit Alamat" : "Tambah Alamat Baru"}
                        </DialogTitle>
                        <p className="text-[11px] text-muted-foreground">
                            Isi detail alamat pengiriman Anda
                        </p>
                    </div>
                </DialogHeader>

                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>
                    <div className="grid grid-cols-1 gap-4 py-4">
                        <InputForm
                            control={form.control}
                            name="label"
                            label="Label (Contoh: Rumah, Kantor)"
                            placeholder="Rumah"
                            required
                        />
                        <InputForm
                            control={form.control}
                            name="street"
                            label="Alamat Jalan"
                            placeholder="Nama jalan, No. rumah, blok, unit"
                            required
                        />
                        <div className="grid grid-cols-2 gap-4">
                            <InputForm
                                control={form.control}
                                name="city"
                                label="Kota/Kabupaten"
                                required
                            />
                            <InputForm
                                control={form.control}
                                name="province"
                                label="Provinsi"
                                required
                            />
                        </div>
                        <div className="grid grid-cols-2 gap-4">
                            <InputForm control={form.control} name="postal_code" label="Kode Pos" />
                        </div>
                        <CheckboxForm
                            control={form.control}
                            name="is_default"
                            label="Jadikan Alamat Utama"
                        />
                    </div>
                    <div className="flex gap-2 pt-4 justify-end border-t mt-4">
                        <Button
                            variant="ghost"
                            size="sm"
                            type="button"
                            onClick={() => onOpenChange(false)}
                            className={compact ? "h-12 text-base text-muted-foreground" : "w-1/4 font-bold text-muted-foreground"}
                        >
                            Batal
                        </Button>
                        <Button
                            size="sm"
                            type="submit"
                            disabled={create.isPending || update.isPending}
                            className={compact ? "h-12 flex-1 text-base" : "w-1/2 font-bold bg-success hover:bg-success text-success-foreground"}
                        >
                            {create.isPending || update.isPending ? (
                                <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                            ) : (
                                <Save className="mr-2 h-4 w-4" />
                            )}
                            Simpan
                        </Button>
                    </div>
                </Form>
            </DialogContent>
        </Dialog>
    );
}

function reportFormError<T extends FieldValues>(
    error: unknown,
    setError: UseFormSetError<T>,
    setErr: ReturnType<typeof useSetAtom<typeof errorAtom>>,
): void {
    const handled = handleApiFormError(error, setError, {
        onUnmappedIssue: (message) => setErr({ message }),
    });
    if (!handled) {
        setErr({
            message: error instanceof ApiClientError ? error.message : "Terjadi kesalahan. Silakan coba lagi.",
        });
    }
}
