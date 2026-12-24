import { createFileRoute } from "@tanstack/react-router";
import { ActivationPage } from "@/features/auth/components/activation-page";

// Public page of an account link (AA-BR7 to AA-BR9). No `beforeLoad` and no `loader`: the server render holds no token,
// and a signed-in person may open it too. The token is in the URL fragment, which the server never receives.
// `no-referrer` and `no-store` keep the page out of caches and out of the Referer header of any later request.
export const Route = createFileRoute("/(auth)/aktivasi")({
  headers: () => ({ "Referrer-Policy": "no-referrer", "Cache-Control": "no-store" }),
  component: ActivationPage,
});
