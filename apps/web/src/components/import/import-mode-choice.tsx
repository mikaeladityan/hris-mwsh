import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";

type Mode = "skip" | "update";

const OPTIONS: ReadonlyArray<{ value: Mode; label: string }> = [
  { value: "skip", label: "Lewati data yang sudah ada" },
  { value: "update", label: "Perbarui data yang sudah ada" },
];

interface Props {
  value: Mode;
  onChange: (mode: Mode) => void;
  disabled?: boolean;
}

/** The mode of an import that has modes (BR45): skip is the default. Sent at execute, not at preview. */
export function ImportModeChoice({ value, onChange, disabled }: Props) {
  return (
    <RadioGroup
      aria-label="Mode impor"
      value={value}
      disabled={disabled}
      onValueChange={(next) => onChange(next === "update" ? "update" : "skip")}
      className="gap-2"
    >
      {OPTIONS.map(({ value: option, label }) => (
        <div key={option} className="flex items-center gap-2">
          <RadioGroupItem id={`import-mode-${option}`} value={option} />
          <Label htmlFor={`import-mode-${option}`}>{label}</Label>
        </div>
      ))}
    </RadioGroup>
  );
}
