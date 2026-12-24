import { useRef } from "react";
import { Camera, Loader2, Trash2, User } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import type { ResponseMeProfileDTO } from "@/lib/contract-types";
import { useFormMe } from "../use.me";

interface PhotoCardProps {
    me: ResponseMeProfileDTO;
    /** The employee shell: a phone has no hover, so a button opens the file picker. */
    compact?: boolean;
}

/** The card "Foto". `/account` and `/me/profile` show the same card (BR30, BR65). */
export function PhotoCard({ me, compact = false }: PhotoCardProps) {
    const { uploadPhoto, deletePhoto } = useFormMe();
    const inputRef = useRef<HTMLInputElement>(null);
    return (
        <Card className="border-border rounded-md shadow-none">
            <CardHeader className="flex flex-row items-center gap-3">
                <div className="p-2.5 bg-primary/10 rounded-md">
                    <Camera className="w-5 h-5 text-primary" />
                </div>
                <div>
                    <CardTitle className="text-base font-bold text-foreground">
                        Foto
                    </CardTitle>
                </div>
            </CardHeader>
            <CardContent className="flex flex-col items-center gap-4">
                <div className="relative group">
                    <div className="w-32 h-32 rounded-full bg-muted border-2 border-border overflow-hidden">
                        {me.profile.photo ? (
                            <img
                                src={me.profile.photo}
                                alt="Profile"
                                className="w-full h-full object-cover"
                            />
                        ) : (
                            <div className="w-full h-full flex items-center justify-center text-muted-foreground">
                                <User className="w-12 h-12" />
                            </div>
                        )}
                    </div>
                    <label className="absolute inset-0 flex items-center justify-center bg-foreground/50 opacity-0 group-hover:opacity-100 rounded-full cursor-pointer transition-opacity">
                        <Camera className="w-6 h-6 text-primary-foreground" />
                        <input
                            ref={inputRef}
                            type="file"
                            className="hidden"
                            accept="image/*"
                            onChange={(e) => {
                                const file = e.target.files?.[0];
                                if (file) uploadPhoto.mutate(file);
                            }}
                        />
                    </label>
                </div>
                <p className="text-[10px] text-muted-foreground text-center">
                    Format: JPG, PNG, WEBP. Max 5MB.
                </p>
                {compact && (
                    <Button
                        variant="outline"
                        type="button"
                        className="min-h-11 rounded-md"
                        disabled={uploadPhoto.isPending}
                        onClick={() => inputRef.current?.click()}
                    >
                        {uploadPhoto.isPending ? <Loader2 className="size-4 animate-spin" /> : <Camera className="size-4" />}
                        {me.profile.photo ? "Ganti Foto" : "Unggah Foto"}
                    </Button>
                )}
                {me.profile.photo && (
                    <Button
                        variant="ghost"
                        size="sm"
                        type="button"
                        disabled={deletePhoto.isPending}
                        onClick={() => deletePhoto.mutate()}
                        className="text-destructive hover:bg-destructive/10 hover:text-destructive font-bold"
                    >
                        {deletePhoto.isPending ? (
                            <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                        ) : (
                            <Trash2 className="mr-2 h-4 w-4" />
                        )}
                        Hapus Foto
                    </Button>
                )}
            </CardContent>
        </Card>
    );
}
