import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { AlertCircle, Loader2, LogIn } from "lucide-react";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { RequestLoginSchema, type RequestLoginDTO } from "../auth.schema";
import { useFormAuth } from "../use.auth";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { handleApiFormError } from "@/lib/utils/error";

interface LoginFormProps {
  next?: string;
}

/**
 * The one text of a refused sign-in (BR43): a wrong identifier and a wrong password look the same, so the screen
 * never says which one failed.
 */
export const LOGIN_FAILED_MESSAGE = "Email, nomor karyawan, atau kata sandi salah.";

export function LoginForm({ next }: LoginFormProps) {
  const [showPassword, setShowPassword] = useState(false);
  const { login } = useFormAuth();
  const navigate = useNavigate();
  const router = useRouter();

  // Before hydration the browser submits a native form. `method="post"` below keeps the fields out of the URL, and
  // the disabled submit button (also for the Enter key) stops that submit. The effect runs only in the browser.
  const [ready, setReady] = useState(false);
  useEffect(() => setReady(true), []);

  // The form holds the text as typed; the schema trims and lower-cases it, so the input type differs from the output.
  const form = useForm<{ identifier: string; password: string }, unknown, RequestLoginDTO>({
    resolver: zodResolver(RequestLoginSchema),
    defaultValues: {
      identifier: "",
      password: "",
    },
  });

  const onSubmit = async (data: RequestLoginDTO) => {
    try {
      await login.mutateAsync(data);

      // Default ke Dashboard. Hormati `next` hanya jika path internal yang aman
      // dan bukan halaman auth (cegah balik ke /login).
      const isSafeNext =
        !!next &&
        next.startsWith("/") &&
        !next.startsWith("//") &&
        !next.startsWith("/login");
      const safeNext = isSafeNext ? next : "/";

      await router.invalidate();
      void navigate({ to: safeNext });
    } catch (error) {
      handleApiFormError(error, form.setError);
    }
  };

  // 401 is a refused sign-in: one text for both causes. 400 is a field error and shows on the field. Others show the API text.
  const globalError = !login.error || login.error.status === 400 ? null : login.error.status === 401 ? LOGIN_FAILED_MESSAGE : login.error.message;

  return (
    <Form methods={form} method="post" onSubmit={form.handleSubmit(onSubmit)}>
      <div className="space-y-5 text-left">
        {globalError && (
          <Alert variant="destructive" className="mb-6">
            <AlertCircle className="h-4 w-4" />
            <AlertTitle>Gagal Masuk</AlertTitle>
            <AlertDescription>{globalError}</AlertDescription>
          </Alert>
        )}

        <InputForm
          control={form.control}
          name="identifier"
          label="Email, nomor karyawan, atau username"
          placeholder="nama@perusahaan.com"
          type="text"
          error={form.formState.errors.identifier}
          autoComplete="username"
          className="bg-background/50"
        />
        <InputForm
          control={form.control}
          name="password"
          label="Password"
          placeholder="••••••••"
          type={showPassword ? "text" : "password"}
          error={form.formState.errors.password}
          autoComplete="current-password"
          showVisibilityToggle
          isVisible={showPassword}
          onToggleVisibility={() => setShowPassword(!showPassword)}
          className="bg-background/50"
        />
      </div>

      <div className="flex items-center justify-end mt-2">
        <Button
          type="button"
          variant="link"
          className="h-auto p-0 text-[11px] font-bold"
        >
          Lupa Kata Sandi?
        </Button>
      </div>

      <Button
        type="submit"
        className="mt-8 w-full font-bold bg-primary hover:bg-primary/90 text-primary-foreground h-11 transition-all active:scale-[0.98]"
        disabled={!ready || login.isPending}
      >
        {login.isPending ? (
          <Loader2 className="mr-2 h-4 w-4 animate-spin" />
        ) : (
          <LogIn className="mr-2 h-4 w-4" />
        )}
        Masuk ke Sistem
      </Button>
    </Form>
  );
}
