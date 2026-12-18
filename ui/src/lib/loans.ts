export const loanFilters = ["ALL", "ACTIVE", "OVERDUE", "RETURNED"] as const;
export type LoanFilter = (typeof loanFilters)[number];

export function loanStatus(
  returnedAt: string | null | undefined,
  isOverdue: boolean,
) {
  if (returnedAt) return { status: "Returned", tone: "green" } as const;
  if (isOverdue) return { status: "Overdue", tone: "red" } as const;
  return { status: "Active", tone: "amber" } as const;
}

export const loanDate = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
  year: "numeric",
});
