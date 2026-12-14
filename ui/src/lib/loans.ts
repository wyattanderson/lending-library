export const loanFilters = ["ALL", "ACTIVE", "OVERDUE", "RETURNED"] as const;
export type LoanFilter = (typeof loanFilters)[number];

export const loanDate = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
  year: "numeric",
});
