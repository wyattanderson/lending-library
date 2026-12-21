import { Suspense, type ReactNode } from "react";
import { cn } from "@/lib/utils";

const tones = {
  green: "bg-[#dcf1e6] text-primary",
  amber: "bg-[#faedc9] text-[#84580b]",
  red: "bg-[#fff0e9] text-destructive",
};

type Status = {
  statusLabel: string;
  status: string;
  tone: keyof typeof tones;
};

export function StatusBadge({ statusLabel, status, tone }: Status) {
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold ${tones[tone]}`}
    >
      <span className="size-1.5 shrink-0 rounded-full bg-current" />
      <span className="sr-only">{statusLabel} </span>
      <span>{status}</span>
    </span>
  );
}

export function DetailHeader({
  art,
  name,
  status,
  className,
  children,
}: {
  art: string;
  name: string;
  status: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cn("mb-8 flex items-center gap-4", className)}>
      <img src={art} alt="" className="w-16 sm:w-20" />
      <div className="min-w-0">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
          <h1 className="wrap-anywhere">{name}</h1>
          <Suspense
            fallback={
              <span
                aria-hidden
                className="h-7 w-24 rounded-full bg-border motion-safe:animate-pulse"
              />
            }
          >
            {status}
          </Suspense>
        </div>
        <p className="mt-1 text-sm text-muted-foreground wrap-anywhere">
          {children}
        </p>
      </div>
    </div>
  );
}
