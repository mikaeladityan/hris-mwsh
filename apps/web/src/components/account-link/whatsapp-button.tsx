import { Button } from "@/components/ui/button";
import type { AccountLinkIssued } from "@/lib/account-link";
import { buildWhatsAppUrl } from "./account-link.format";

/**
 * "Kirim lewat WhatsApp" (AA-BR13, AA-AC18). An anchor, so a pop-up blocker does not stop it. The URL holds only the
 * number and the fixed message. Hidden when the account has no usable number; the copy button stays.
 */
export function AccountLinkWhatsAppButton({ issued, name }: { issued: AccountLinkIssued; name: string }) {
  const url = buildWhatsAppUrl({
    number: issued.whatsapp_number,
    purpose: issued.purpose,
    name,
    link: issued.link,
    expiresAt: issued.expires_at,
  });
  if (!url) return null;
  return (
    <Button asChild variant="outline" size="sm">
      <a href={url} target="_blank" rel="noopener noreferrer">
        Kirim lewat WhatsApp
      </a>
    </Button>
  );
}
