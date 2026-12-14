import * as Dialog from "@radix-ui/react-dialog";
import { ChevronRight, X } from "lucide-react";
import { graphql, useFragment } from "react-relay";
import type { LoanTable_loan$key } from "./__generated__/LoanTable_loan.graphql";
import { Button } from "./ui/button";

const date = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
  year: "numeric",
});

type LoanView = "loans" | "active" | "history" | "current" | "equipmentHistory";

function loanColumns(view: LoanView) {
  return {
    showBorrower: view === "current" || view === "equipmentHistory",
    history: view === "history" || view === "equipmentHistory",
  };
}

const emptyMessage = {
  loans: "No matching loans.",
  active: "No active loans.",
  history: "No borrowing history.",
  current: "No current loan.",
  equipmentHistory: "No loan history.",
};

export function LoanTable({
  edges,
  view = "loans",
}: {
  edges: readonly { node: LoanTable_loan$key & { id: string } }[];
  view?: LoanView;
}) {
  if (!edges.length)
    return (
      <p className="border-t p-6 text-muted-foreground">{emptyMessage[view]}</p>
    );
  return (
    <table className="data-table">
      <LoanTableHead view={view} />
      <tbody>
        {edges.map(({ node }) => (
          <LoanRow key={node.id} loan={node} view={view} />
        ))}
      </tbody>
    </table>
  );
}

function LoanTableHead({ view }: { view: LoanView }) {
  const { showBorrower, history } = loanColumns(view);
  return (
    <thead>
      <tr>
        <th>{showBorrower ? "Borrower" : "Equipment"}</th>
        {(history || view === "loans") && (
          <th className="hidden sm:table-cell">
            {history ? "Checked out" : "Borrower"}
          </th>
        )}
        <th>{history ? "Returned" : "Due date"}</th>
        <th className="w-8">
          <span className="sr-only">Details</span>
        </th>
      </tr>
    </thead>
  );
}

export function LoanTableSkeleton({
  view,
  rows,
}: {
  view: Exclude<LoanView, "loans">;
  rows: number;
}) {
  if (rows === 0)
    return (
      <div className="border-t p-6" aria-hidden>
        <div className="my-1.5 h-3 w-32 rounded bg-border motion-safe:animate-pulse" />
      </div>
    );
  return (
    <table aria-hidden className="data-table">
      <LoanTableHead view={view} />
      <tbody className="motion-safe:animate-pulse">
        {Array.from({ length: rows }, (_, index) => (
          <tr key={index}>
            <td>
              <div className="my-1 h-3 w-28 max-w-full rounded bg-border" />
              <div className="mt-2 mb-1 h-2 w-14 rounded bg-border" />
            </td>
            {loanColumns(view).history && (
              <td className="hidden sm:table-cell">
                <div className="h-3 w-20 rounded bg-border" />
              </td>
            )}
            <td>
              <div className="h-3 w-16 rounded bg-border" />
            </td>
            <td />
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function LoanRow({ loan, view }: { loan: LoanTable_loan$key; view: LoanView }) {
  const { showBorrower, history } = loanColumns(view);
  const { equipment, borrower, checkedOutAt, dueAt, isOverdue, returnedAt } =
    useFragment(
      graphql`
        fragment LoanTable_loan on Loan {
          equipment {
            name
            assetTag
          }
          borrower {
            name
          }
          checkedOutAt
          dueAt
          isOverdue
          returnedAt
        }
      `,
      loan,
    );
  const due = date.format(new Date(dueAt));
  const checkedOut = (
    <time dateTime={checkedOutAt}>{date.format(new Date(checkedOutAt))}</time>
  );
  return (
    <tr className="relative hover:bg-muted/60">
      <td>
        <Dialog.Root>
          <Dialog.Trigger className="cursor-pointer text-left font-semibold after:absolute after:inset-0">
            {showBorrower ? borrower.name : equipment.name}
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className="fixed inset-0 bg-black/35" />
            <Dialog.Content className="panel fixed top-1/2 left-1/2 w-[min(24rem,90vw)] -translate-1/2 p-6">
              <Dialog.Title className="text-xl font-semibold">
                {equipment.name}
              </Dialog.Title>
              <Dialog.Description className="text-muted-foreground">
                {equipment.assetTag} · Loan details
              </Dialog.Description>
              <dl className="mt-5 grid grid-cols-2 gap-3 border-t pt-5 text-sm">
                <dt>Borrower</dt>
                <dd>{borrower.name}</dd>
                <dt>Checked out</dt>
                <dd>{checkedOut}</dd>
                <dt>Due date</dt>
                <dd>{due}</dd>
                <dt>Status</dt>
                <dd>
                  {returnedAt
                    ? "Returned " + date.format(new Date(returnedAt))
                    : isOverdue
                      ? "Overdue"
                      : "Active"}
                </dd>
              </dl>
              <Dialog.Close asChild>
                <Button
                  variant="ghost"
                  aria-label="Close"
                  className="absolute right-4 top-4"
                >
                  <X />
                </Button>
              </Dialog.Close>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <span className="block text-xs mt-1 text-muted-foreground">
          {!showBorrower && (
            <span className={view === "loans" ? "hidden sm:inline" : undefined}>
              {equipment.assetTag}
            </span>
          )}
          {view === "current" && <>Out {checkedOut}</>}
          {view === "loans" && (
            <span className="sm:hidden">{borrower.name}</span>
          )}
          {history && (
            <span className="block mt-1 sm:hidden">Out {checkedOut}</span>
          )}
        </span>
      </td>
      {(history || view === "loans") && (
        <td className="hidden sm:table-cell">
          {history ? checkedOut : borrower.name}
        </td>
      )}
      {history ? (
        <td>
          {returnedAt ? (
            <time dateTime={returnedAt}>
              {date.format(new Date(returnedAt))}
            </time>
          ) : (
            <span
              className={`rounded-md px-2 py-1 text-xs font-semibold ${isOverdue ? "bg-[#fff0e9] text-destructive" : "bg-[#faedc9] text-[#84580b]"}`}
            >
              {isOverdue ? "Overdue" : "On loan"}
            </span>
          )}
        </td>
      ) : (
        <td>
          <time
            dateTime={dueAt}
            className={
              isOverdue
                ? "rounded-md bg-[#fff0e9] px-2 py-1 text-xs font-semibold text-destructive whitespace-nowrap"
                : "text-xs"
            }
          >
            {due}
          </time>
          {(view === "active" || view === "current") && isOverdue && (
            <span className="mt-1 block px-2 text-xs font-medium text-destructive">
              Overdue
            </span>
          )}
          {returnedAt && (
            <span className="block text-xs text-muted-foreground">
              Returned
            </span>
          )}
        </td>
      )}
      <td>
        <ChevronRight aria-hidden className="size-4 text-muted-foreground" />
      </td>
    </tr>
  );
}
