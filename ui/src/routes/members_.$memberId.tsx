import { CatchBoundary, createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { Suspense, useState, type ReactNode } from "react";
import { graphql, useLazyLoadQuery } from "react-relay";
import membersArt from "@/art/members.svg";
import { LoanTable, LoanTableSkeleton } from "@/components/LoanTable";
import {
  PaginatedTable,
  pageSearch,
  useDeferredPage,
} from "@/components/Pagination";
import { Button } from "@/components/ui/button";
import type { membersDetailQuery } from "./__generated__/membersDetailQuery.graphql";
import type { membersCachedCountQuery } from "./__generated__/membersCachedCountQuery.graphql";
import type { membersActiveLoansQuery } from "./__generated__/membersActiveLoansQuery.graphql";
import type { membersHistoryQuery } from "./__generated__/membersHistoryQuery.graphql";

export const Route = createFileRoute("/members_/$memberId")({
  validateSearch: (search): { after?: string; membersAfter?: string } => ({
    ...pageSearch(search),
    membersAfter:
      typeof search.membersAfter === "string" ? search.membersAfter : undefined,
  }),
  component: MemberDetail,
});

function MemberDetail() {
  const { memberId } = Route.useParams();
  const { membersAfter, after } = Route.useSearch();
  const { member } = useLazyLoadQuery<membersDetailQuery>(
    graphql`
      query membersDetailQuery($id: ID!) @throwOnFieldError {
        member(id: $id) {
          id
          name
          status
        }
      }
    `,
    { id: memberId },
  );
  // The directory already has this count. A direct visit can wait for the
  // active loans response instead of making the header depend on it.
  const cached = useLazyLoadQuery<membersCachedCountQuery>(
    graphql`
      query membersCachedCountQuery($id: ID!) {
        member(id: $id) {
          activeLoanCount
        }
      }
    `,
    { id: memberId },
    { fetchPolicy: "store-only" },
  );

  return (
    <>
      <Link
        to="/members"
        search={{ after: membersAfter }}
        className="mb-5 inline-flex items-center gap-2 text-sm font-semibold text-primary hover:underline"
      >
        <ArrowLeft className="size-4" /> Back to members
      </Link>
      {!member ? (
        <h1>Member not found</h1>
      ) : (
        <>
          <div className="mb-8 flex items-center gap-4">
            <img src={membersArt} alt="" className="w-16 sm:w-20" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                <h1 className="wrap-anywhere">{member.name}</h1>
                <span
                  className={`flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-semibold ${member.status === "ACTIVE" ? "bg-[#dcf1e6] text-primary" : "bg-[#fff0e9] text-destructive"}`}
                >
                  <span className="size-1.5 rounded-full bg-current" />
                  <span className="sr-only">Membership status </span>
                  <span>
                    {member.status === "ACTIVE" ? "Active" : "Suspended"}
                  </span>
                </span>
              </div>
              <p className="mt-1 text-sm text-muted-foreground wrap-anywhere">
                Member ID · {member.id}
              </p>
            </div>
          </div>
          <div
            key={member.id}
            className="grid items-start gap-6 lg:grid-cols-[1fr_1.75fr]"
          >
            <LoanSection view="active" count={cached.member?.activeLoanCount}>
              {(attempt) => <ActiveLoans id={member.id} attempt={attempt} />}
            </LoanSection>
            <LoanSection view="history" after={after}>
              {(attempt) => (
                <History id={member.id} after={after} attempt={attempt} />
              )}
            </LoanSection>
          </div>
        </>
      )}
    </>
  );
}

const loanTitles = { active: "Active loans", history: "Borrowing history" };

function LoanSection({
  view,
  count,
  children,
  after,
}: {
  view: keyof typeof loanTitles;
  count?: number;
  children: (attempt: number) => ReactNode;
  after?: string;
}) {
  const [attempt, setAttempt] = useState(0);
  const title = loanTitles[view];
  return (
    <section aria-label={title}>
      <CatchBoundary
        getResetKey={() => `${attempt}:${after ?? ""}`}
        errorComponent={() => (
          <div className="panel p-6">
            <p role="alert" className="mb-3">
              Couldn’t load {title.toLowerCase()}.
            </p>
            <Button variant="outline" onClick={() => setAttempt(attempt + 1)}>
              Try again
            </Button>
          </div>
        )}
      >
        <Suspense
          fallback={
            <div className="panel">
              <LoanHeading title={title} count={count} />
              <span className="sr-only" role="status">
                Loading {title.toLowerCase()}…
              </span>
              <LoanTableSkeleton view={view} rows={count ?? 4} />
            </div>
          }
        >
          {children(attempt)}
        </Suspense>
      </CatchBoundary>
    </section>
  );
}

function LoanHeading({ title, count }: { title: string; count?: number }) {
  return (
    <div className="flex items-center gap-3 p-4 sm:px-6 sm:py-5">
      <h2>{title}</h2>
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

function queryOptions(attempt: number) {
  return {
    fetchKey: attempt,
    fetchPolicy: attempt
      ? ("network-only" as const)
      : ("store-or-network" as const),
  };
}

function ActiveLoans({ id, attempt }: { id: string; attempt: number }) {
  const { member } = useLazyLoadQuery<membersActiveLoansQuery>(
    graphql`
      query membersActiveLoansQuery($id: ID!) {
        member(id: $id) {
          activeLoans(first: 5) {
            totalCount
            edges {
              node {
                id
                ...LoanTable_loan
              }
            }
          }
        }
      }
    `,
    { id },
    queryOptions(attempt),
  );
  if (!member?.activeLoans) throw new Error("Active loans unavailable");
  const { edges, totalCount } = member.activeLoans;
  return (
    <div className="panel">
      <LoanHeading title={loanTitles.active} count={totalCount} />
      <LoanTable edges={edges} view="active" />
    </div>
  );
}

const historyQuery = graphql`
  query membersHistoryQuery($id: ID!, $after: String) {
    member(id: $id) {
      loanHistory(first: 10, after: $after) {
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
    }
  }
`;

function History({
  id,
  after,
  attempt,
}: {
  id: string;
  after?: string;
  attempt: number;
}) {
  const navigate = Route.useNavigate();
  const { page, isPending } = useDeferredPage(historyQuery, { id, after });
  const { member } = useLazyLoadQuery<membersHistoryQuery>(
    historyQuery,
    page,
    queryOptions(attempt),
  );
  if (!member?.loanHistory) throw new Error("Borrowing history unavailable");
  const { edges, totalCount, pageInfo } = member.loanHistory;
  return (
    <PaginatedTable
      isPending={isPending}
      pageInfo={pageInfo}
      after={page.after}
      onChange={(after) =>
        navigate({ search: (prev) => ({ ...prev, after }), resetScroll: false })
      }
    >
      <LoanHeading title={loanTitles.history} count={totalCount} />
      <LoanTable edges={edges} view="history" />
    </PaginatedTable>
  );
}
