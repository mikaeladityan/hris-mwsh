import { Download } from "lucide-react";
import { Button } from "@/components/ui/button";

interface Props {
  /** The BFF download route of the module template. */
  href: string;
  filename: string;
  label?: string;
}

/** The templat link next to the file chooser (BR9, BR18): an outline button around a download link. */
export function TemplateDownloadButton({ href, filename, label = "Unduh Templat CSV" }: Props) {
  return (
    <Button asChild variant="outline">
      <a href={href} download={filename}>
        <Download aria-hidden="true" />
        {label}
      </a>
    </Button>
  );
}
