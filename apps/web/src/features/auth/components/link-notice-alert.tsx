import { Info } from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { LINK_NOTICE_TEXT, type LinkNotice } from "../login-notice";

/** Status of the sign-in page after a password was set with a link (DS-M01). The text is fixed by the enum (FS04). */
export function LinkNoticeAlert({ notice }: { notice: LinkNotice }) {
  const { title, body } = LINK_NOTICE_TEXT[notice];
  return (
    <Alert className="rounded-md">
      <Info aria-hidden="true" />
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>{body}</AlertDescription>
    </Alert>
  );
}
