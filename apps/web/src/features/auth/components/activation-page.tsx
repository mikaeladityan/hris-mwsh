import { useEffect, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Link, useNavigate } from "@tanstack/react-router";
import { Loader2, TriangleAlert } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { ApiClientError } from "@/lib/api-error";
import { brand } from "@/lib/brand";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { handleApiFormError } from "@/lib/utils/error";
import {
  RequestAuthLinkRedeemSchema,
  toRequestAuthLinkRedeem,
  type RequestAuthLinkRedeemDTO,
  type RequestAuthLinkRedeemFormValues,
} from "../auth.schema";
import { parseLinkToken } from "../link-token";
import { useFormAuthLinkRedeem } from "../use.auth";

// `reading`: the first render, before the effect read the fragment (the server render has none). `refused`: no usable
// link, or a confirmed 404. `unknown`: a send whose answer was lost.
type Phase = "reading" | "form" | "refused" | "unknown";
type FormNotice = "rate_limited" | "unavailable" | "failed";

const NOTICE_TEXT: Record<FormNotice, string> = {
  rate_limited: "Terlalu banyak percobaan. Coba lagi beberapa menit lagi.",
  unavailable: "Layanan sedang terganggu. Coba lagi sebentar lagi.",
  failed: "Kata sandi belum tersimpan. Coba lagi.",
};

/**
 * Public page `/aktivasi` (auth/ui.md → Public page; AA-BR7 to AA-BR9). The token comes from the URL fragment. The
 * page copies it to memory and removes the fragment before any request, so history, reload, and Referer hold no token.
 * The token and the password live in refs and the form only, and drop on success and on a confirmed refusal.
 */
export function ActivationPage() {
  const navigate = useNavigate();
  const redeem = useFormAuthLinkRedeem();
  const [phase, setPhase] = useState<Phase>("reading");
  const [notice, setNotice] = useState<FormNotice | null>(null);
  const token = useRef<string | null>(null);
  const fragmentRead = useRef(false);
  const lastBody = useRef<RequestAuthLinkRedeemDTO | null>(null);
  const sendLost = useRef(false);

  const form = useForm<RequestAuthLinkRedeemFormValues, unknown, Parameters<typeof toRequestAuthLinkRedeem>[1]>({
    resolver: zodResolver(RequestAuthLinkRedeemSchema),
    defaultValues: { password: "", password_confirm: "" },
  });
  const [showPassword, setShowPassword] = useState(false);

  // The ref keeps a second run (StrictMode) from reading the already removed fragment.
  useEffect(() => {
    if (fragmentRead.current) return;
    fragmentRead.current = true;
    token.current = parseLinkToken(window.location.hash);
    if (window.location.hash) window.history.replaceState(null, "", window.location.pathname + window.location.search);
    setPhase(token.current ? "form" : "refused");
  }, []);

  const forget = () => {
    token.current = null;
    lastBody.current = null;
    // The page stays mounted after a confirmed refusal: the form holds the password until it is reset.
    form.reset();
  };

  const send = async (body: RequestAuthLinkRedeemDTO): Promise<void> => {
    lastBody.current = body;
    setNotice(null);
    try {
      const answer = await redeem.mutateAsync(body);
      forget();
      void navigate({ to: "/login", search: { notice: answer.account_active ? "link_done" : "link_done_pending" } });
    } catch (error) {
      if (error instanceof ApiClientError && error.status === 404) {
        // After a lost send the first call may have won: the uniform 404 then proves nothing about the link.
        if (sendLost.current) return setPhase("unknown");
        forget();
        return setPhase("refused");
      }
      if (classifyMutationOutcome(error) === "uncertain") {
        sendLost.current = true;
        return setPhase("unknown");
      }
      // A confirmed refusal: the screen that is active shows it. After a lost send that is the "unknown" screen, and a
      // field error needs the form, so the form returns for it (AA-AC11, AA-AC12). `sendLost` stays, so a later 404
      // still reads as "belum dapat dipastikan" (AA-AC32).
      if (handleApiFormError(error, form.setError)) return setPhase("form");
      if (error instanceof ApiClientError && error.status === 429) return setNotice("rate_limited");
      if (error instanceof ApiClientError && error.status === 503) return setNotice("unavailable");
      setNotice("failed");
    }
  };

  const onSubmit = async (values: Parameters<typeof toRequestAuthLinkRedeem>[1]) => {
    if (!token.current) return setPhase("refused");
    await send(toRequestAuthLinkRedeem(token.current, values));
  };

  // The warning of a 429, a 503, or another refusal. It shows on the form and on the "unknown" screen alike.
  const noticeAlert = notice && (
    <Alert variant="warning">
      <TriangleAlert aria-hidden="true" />
      <AlertDescription>{NOTICE_TEXT[notice]}</AlertDescription>
    </Alert>
  );

  return (
    <div className="flex min-h-screen w-full items-center justify-center px-4 py-12">
      <div className="w-full max-w-[420px] space-y-6">
        <div className="flex flex-col items-center space-y-2 text-center">
          <span className="font-mono text-[10px] font-black uppercase tracking-[0.4em] text-primary/60">Human Resource Information System</span>
          <span className="text-4xl font-black uppercase tracking-tighter text-primary">{brand.name}</span>
        </div>

        <Card className="rounded-md border border-border/60 shadow-none">
          <CardHeader className="pt-8 text-center">
            <h1 className="text-2xl font-bold tracking-tight">Atur Kata Sandi</h1>
          </CardHeader>
          <CardContent className="flex flex-col gap-5 pb-8">
            {phase === "refused" && (
              <>
                <Alert variant="destructive">
                  <AlertDescription>Tautan tidak berlaku. Minta HR membuat tautan baru.</AlertDescription>
                </Alert>
                <Button asChild variant="outline" className="h-11">
                  <Link to="/login">Ke Halaman Masuk</Link>
                </Button>
              </>
            )}

            {phase === "unknown" && (
              <>
                <Alert variant="warning">
                  <TriangleAlert aria-hidden="true" />
                  <AlertTitle>Penyimpanan belum dapat dipastikan</AlertTitle>
                  <AlertDescription>
                    Kami belum bisa memastikan kata sandi Anda tersimpan. Coba masuk dengan kata sandi baru. Jika gagal, kembali ke
                    tab ini dan pilih Kirim Ulang.
                  </AlertDescription>
                </Alert>
                {noticeAlert}
                <div className="flex flex-col gap-2 sm:flex-row">
                  {/* A new tab keeps this page, its token, and "Kirim Ulang" alive: the fragment is gone on a return (AA-AC32). */}
                  <Button asChild className="h-11 font-bold sm:flex-1">
                    <Link to="/login" target="_blank" rel="noopener noreferrer">
                      Coba Masuk
                    </Link>
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    className="h-11 sm:flex-1"
                    disabled={redeem.isPending}
                    onClick={() => lastBody.current && void send(lastBody.current)}
                  >
                    Kirim Ulang
                  </Button>
                </div>
              </>
            )}

            {phase === "form" && (
              <Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>
                <div className="space-y-5 text-left">
                  {noticeAlert}
                  <InputForm
                    control={form.control}
                    name="password"
                    label="Kata sandi baru"
                    type={showPassword ? "text" : "password"}
                    autoComplete="new-password"
                    error={form.formState.errors.password}
                    showVisibilityToggle
                    isVisible={showPassword}
                    onToggleVisibility={() => setShowPassword((value) => !value)}
                    className="h-11"
                  />
                  <InputForm
                    control={form.control}
                    name="password_confirm"
                    label="Ulangi kata sandi baru"
                    type={showPassword ? "text" : "password"}
                    autoComplete="new-password"
                    error={form.formState.errors.password_confirm}
                    className="h-11"
                  />
                  <p className="text-xs text-muted-foreground">Pakai minimal 8 karakter dengan huruf, angka, dan simbol.</p>
                </div>
                <Button type="submit" className="mt-6 h-11 w-full font-bold" disabled={redeem.isPending}>
                  {redeem.isPending ? <Loader2 className="mr-2 h-4 w-4 animate-spin" /> : null}
                  {redeem.isPending ? "Menyimpan..." : "Simpan Kata Sandi"}
                </Button>
              </Form>
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
}
