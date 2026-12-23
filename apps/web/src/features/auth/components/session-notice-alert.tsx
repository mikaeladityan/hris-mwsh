import { Info, TriangleAlert } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import type { SessionNotice } from "@/lib/session-notice";
import { SESSION_NOTICE_TEXT } from "../login-notice";

/**
 * Status of the sign-in page after a session ended (DS-M01). It stays for the page load and has no close button.
 * The text is fixed by the enum: nothing from the URL or the server reaches it (FS04).
 */
export function SessionNoticeAlert({ notice }: { notice: SessionNotice }) {
  const { title, body, severity } = SESSION_NOTICE_TEXT[notice];
  const warning = severity === "warning";
  return (
    <Alert variant={warning ? "warning" : "default"} className="rounded-md">
      {warning ? <TriangleAlert aria-hidden="true" /> : <Info aria-hidden="true" />}
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>{body}</AlertDescription>
    </Alert>
  );
}
