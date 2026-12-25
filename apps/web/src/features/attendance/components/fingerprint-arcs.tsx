import { cn } from "@/lib/utils";

/** Broken circles, as a fingerprint. Each arc: radius, visible part in percent, rotation. */
const ARCS = [
  [40, 62, 150],
  [76, 78, 105],
  [112, 54, 190],
  [148, 84, 130],
  [184, 66, 165],
] as const;

interface FingerprintArcsProps {
  className?: string;
}

/** The decoration of the dark panel (attendance DESIGN.md → Hero panel). The panel clips it. */
export function FingerprintArcs({ className }: FingerprintArcsProps) {
  return (
    <svg
      viewBox="0 0 400 400"
      fill="none"
      aria-hidden="true"
      className={cn("pointer-events-none absolute -top-12 -right-20 size-64 text-ring opacity-20", className)}
    >
      {ARCS.map(([radius, visible, rotation]) => (
        <circle
          key={radius}
          cx="200"
          cy="200"
          r={radius}
          pathLength="100"
          stroke="currentColor"
          strokeWidth="13"
          strokeLinecap="round"
          strokeDasharray={`${visible} 100`}
          transform={`rotate(${rotation} 200 200)`}
        />
      ))}
    </svg>
  );
}
