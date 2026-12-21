import { CatchBoundary } from "@tanstack/react-router";
import {
  Suspense,
  useState,
  useRef,
  useEffect,
  useTransition,
  type ReactNode,
} from "react";
import { graphql, useFragment } from "react-relay";
import type { LoanSections_history$key } from "./__generated__/LoanSections_history.graphql";
import { LoanTable, LoanTableSkeleton } from "./LoanTable";
import { PaginatedTable } from "./Pagination";
import { Button } from "./ui/button";

const loanTitles = {
  active: "Active loans",
  history: "Borrowing history",
  current: "Current loan",
  equipmentHistory: "Loan history",
};

export function LoanSection({
  view,
  count,
  children,
  after,
}: {
  view: keyof typeof loanTitles;
  count?: number;
  children: ReactNode;
  after?: string;
}) {
  const [attempt, setAttempt] = useState(0);
  const title = loanTitles[view];
  return (
    <section aria-label={title}>
      <CatchBoundary
        getResetKey={() => `${attempt}:${after ?? ""}`}
        errorComponent={() => (
          <LoanError view={view} onRetry={() => setAttempt(attempt + 1)} />
        )}
      >
        <Suspense fallback={<LoanSectionSkeleton view={view} count={count} />}>
          {children}
        </Suspense>
      </CatchBoundary>
    </section>
  );
}

export function LoanSectionSkeleton({
  view,
  count,
}: {
  view: keyof typeof loanTitles;
  count?: number;
}) {
  return (
    <div className="panel">
      <LoanHeading view={view} count={count} />
      <span className="sr-only" role="status">
        Loading {loanTitles[view].toLowerCase()}…
      </span>
      <LoanTableSkeleton view={view} rows={count ?? 4} />
    </div>
  );
}

export function LoanHeading({
  view,
  count,
}: {
  view: keyof typeof loanTitles;
  count?: number;
}) {
  return (
    <div className="flex items-center gap-3 p-4 sm:px-6 sm:py-5">
      <h2>{loanTitles[view]}</h2>
      {count === undefined ? (
        <span
          aria-hidden
          className="h-6 w-8 rounded-full bg-border motion-safe:animate-pulse"
        />
      ) : (
        <span className="rounded-full bg-muted px-2.5 py-1 text-xs font-semibold text-primary">
          {count}
        </span>
      )}
    </div>
  );
}

export function LoanError({
  view,
  onRetry,
}: {
  view: keyof typeof loanTitles;
  onRetry: () => void;
}) {
  return (
    <div className="panel p-6">
      <p role="alert" className="mb-3">
        Couldn’t load {loanTitles[view].toLowerCase()}.
      </p>
      <Button variant="outline" onClick={onRetry}>
        Try again
      </Button>
    </div>
  );
}

export function LoanHistory({
  view,
  history,
  initialAfter,
  refetch,
  after,
  onChange,
}: {
  view: "history" | "equipmentHistory";
  history: LoanSections_history$key | null | undefined;
  initialAfter?: string;
  refetch: (
    variables: { after: string | null },
    options: { fetchPolicy: "store-or-network" | "network-only" },
  ) => void;
  after?: string;
  onChange: (after?: string) => void;
}) {
  const data = useFragment(
    graphql`
      fragment LoanSections_history on LoanConnection {
        totalCount
        edges {
          node {
            id
            ...LoanTable_loan
          }
        }
        pageInfo {
          hasNextPage
          endCursor
        }
      }
    `,
    history,
  );
  // Follow the URL for pagination, including browser Back and Forward.
  const cursor = useRef(initialAfter);
  const [isPending, startTransition] = useTransition();
  useEffect(() => {
    if (cursor.current === after) return;
    cursor.current = after;
    startTransition(() => {
      refetch({ after: after ?? null }, { fetchPolicy: "store-or-network" });
    });
  }, [after, refetch]);

  if (!data)
    return (
      <LoanError
        view={view}
        onRetry={() =>
          refetch({ after: after ?? null }, { fetchPolicy: "network-only" })
        }
      />
    );
  return (
    <PaginatedTable
      isPending={isPending}
      pageInfo={data.pageInfo}
      after={after}
      onChange={onChange}
    >
      <LoanHeading view={view} count={data.totalCount} />
      <LoanTable edges={data.edges} view={view} />
    </PaginatedTable>
  );
}
