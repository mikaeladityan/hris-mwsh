import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { AlertCircle, Loader2, LogIn } from "lucide-react";
import { useState } from "react";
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

export function LoginForm({ next }: LoginFormProps) {
  const [showPassword, setShowPassword] = useState(false);
  const { login } = useFormAuth();
  const navigate = useNavigate();
  const router = useRouter();

  const form = useForm<RequestLoginDTO>({
    resolver: zodResolver(RequestLoginSchema),
    defaultValues: {
      email: "",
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

  const globalError =
    login.error && login.error.status !== 400 ? login.error.message : null;

  return (
    <Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>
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
          name="email"
          label="Email Address"
          placeholder="nama@perusahaan.com"
          type="email"
          error={form.formState.errors.email}
          autoComplete="email"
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
        <button
          type="button"
          className="text-[11px] font-bold text-primary hover:text-primary/80 transition-colors"
        >
          Lupa Kata Sandi?
        </button>
      </div>

      <Button
        type="submit"
        className="mt-8 w-full font-bold bg-primary hover:bg-primary/90 text-white h-11 transition-all active:scale-[0.98]"
        disabled={login.isPending}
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
