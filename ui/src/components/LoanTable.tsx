import { Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { graphql, useFragment } from "react-relay";
import type { LoanTable_loan$key } from "./__generated__/LoanTable_loan.graphql";
import { loanDate, loanStatus } from "@/lib/loans";
import { StatusBadge } from "./DetailHeader";

const views = {
  overview: { from: "overview", empty: "No overdue loans." },
  loans: { from: undefined, empty: "No matching loans." },
  active: { from: "member", empty: "No active loans." },
  history: { from: "member", empty: "No borrowing history." },
  current: { from: "equipment", empty: "No current loan." },
  equipmentHistory: { from: "equipment", empty: "No loan history." },
} as const;

type LoanView = keyof typeof views;

function loanColumns(view: LoanView) {
  return {
    list: view === "loans" || view === "overview",
    showBorrower: views[view].from === "equipment",
    history: view === "history" || view === "equipmentHistory",
  };
}

export function LoanTable({
  edges,
  view = "loans",
}: {
  edges: readonly { node: LoanTable_loan$key & { id: string } }[];
  view?: LoanView;
}) {
  if (!edges.length)
    return (
      <p className="border-t p-6 text-muted-foreground">{views[view].empty}</p>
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
  const { list, showBorrower, history } = loanColumns(view);
  return (
    <thead>
      <tr>
        <th>{showBorrower ? "Borrower" : "Equipment"}</th>
        {(history || list) && (
          <th className="hidden sm:table-cell">
            {history ? "Checked out" : "Borrower"}
          </th>
        )}
        {view === "loans" ? (
          <>
            <th className="hidden md:table-cell">Checked out</th>
            <th className="hidden sm:table-cell">Due date</th>
            <th>Status</th>
          </>
        ) : (
          <th>{history ? "Returned" : "Due date"}</th>
        )}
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
  view: Exclude<LoanView, "loans" | "overview">;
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
  const { list, showBorrower, history } = loanColumns(view);
  const {
    id,
    equipment,
    borrower,
    checkedOutAt,
    dueAt,
    isOverdue,
    returnedAt,
  } = useFragment(
    graphql`
      fragment LoanTable_loan on Loan {
        id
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
  const due = loanDate.format(new Date(dueAt));
  const checkedOut = (
    <time dateTime={checkedOutAt}>
      {loanDate.format(new Date(checkedOutAt))}
    </time>
  );
  return (
    <tr className="relative hover:bg-muted/60">
      <td className="wrap-anywhere">
        <Link
          to="/loans/$loanId"
          params={{ loanId: id }}
          search={(prev) => ({ ...prev, from: views[view].from })}
          className="font-semibold after:absolute after:inset-0 hover:underline"
        >
          {showBorrower ? borrower.name : equipment.name}
        </Link>
        <span className="block text-xs mt-1 text-muted-foreground">
          {!showBorrower && (
            <span className={list ? "hidden sm:inline" : undefined}>
              {equipment.assetTag}
            </span>
          )}
          {view === "current" && <>Out {checkedOut}</>}
          {list && <span className="sm:hidden">{borrower.name}</span>}
          {history && (
            <span className="block mt-1 sm:hidden">Out {checkedOut}</span>
          )}
        </span>
      </td>
      {(history || list) && (
        <td className="hidden sm:table-cell">
          {history ? checkedOut : borrower.name}
        </td>
      )}
      {view === "loans" ? (
        <>
          <td className="hidden md:table-cell">{checkedOut}</td>
          <td className="hidden sm:table-cell">
            <time dateTime={dueAt}>{due}</time>
          </td>
          <td>
            <StatusBadge
              statusLabel="Loan status"
              {...loanStatus(returnedAt, isOverdue)}
            />
            <span className="mt-1 block text-xs whitespace-nowrap text-muted-foreground sm:hidden">
              {returnedAt ? (
                <time dateTime={returnedAt}>
                  {loanDate.format(new Date(returnedAt))}
                </time>
              ) : (
                <>
                  Due <time dateTime={dueAt}>{due}</time>
                </>
              )}
            </span>
          </td>
        </>
      ) : history ? (
        <td>
          {returnedAt ? (
            <time dateTime={returnedAt}>
              {loanDate.format(new Date(returnedAt))}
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
        </td>
      )}
      <td>
        <ChevronRight aria-hidden className="size-4 text-muted-foreground" />
      </td>
    </tr>
  );
}
