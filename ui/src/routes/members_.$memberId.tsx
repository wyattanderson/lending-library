import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { graphql, useLazyLoadQuery } from "react-relay";
import membersArt from "@/art/members.svg";
import { LoanTable } from "@/components/LoanTable";
import { pageSearch, useDeferredPage } from "@/components/Pagination";
import {
  LoanSection,
  LoanHeading,
  LoanHistory,
  queryOptions,
} from "@/components/LoanSections";
import { DetailHeader } from "@/components/DetailHeader";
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
  const { node } = useLazyLoadQuery<membersDetailQuery>(
    graphql`
      query membersDetailQuery($id: ID!) @throwOnFieldError {
        node(id: $id) {
          ... on Member @alias(as: "member") {
            id
            name
            status
          }
        }
      }
    `,
    { id: memberId },
  );
  const member = node?.member;
  // The directory already has this count. A direct visit can wait for the
  // active loans response instead of making the header depend on it.
  const cached = useLazyLoadQuery<membersCachedCountQuery>(
    graphql`
      query membersCachedCountQuery($id: ID!) {
        node(id: $id) {
          ... on Member @alias(as: "member") {
            activeLoanCount
          }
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
          <DetailHeader
            art={membersArt}
            name={member.name}
            statusLabel="Membership status"
            status={member.status === "ACTIVE" ? "Active" : "Suspended"}
            tone={member.status === "ACTIVE" ? "green" : "red"}
          >
            Member ID · {member.id}
          </DetailHeader>
          <div
            key={member.id}
            className="grid items-start gap-6 lg:grid-cols-[1fr_1.75fr]"
          >
            <LoanSection
              view="active"
              count={cached.node?.member?.activeLoanCount}
            >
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

function ActiveLoans({ id, attempt }: { id: string; attempt: number }) {
  const { node } = useLazyLoadQuery<membersActiveLoansQuery>(
    graphql`
      query membersActiveLoansQuery($id: ID!) {
        node(id: $id) {
          ... on Member @alias(as: "member") {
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
      }
    `,
    { id },
    queryOptions(attempt),
  );
  if (!node?.member?.activeLoans) throw new Error("Active loans unavailable");
  const { edges, totalCount } = node.member.activeLoans;
  return (
    <div className="panel">
      <LoanHeading view="active" count={totalCount} />
      <LoanTable edges={edges} view="active" />
    </div>
  );
}

const historyQuery = graphql`
  query membersHistoryQuery($id: ID!, $after: String) {
    node(id: $id) {
      ... on Member @alias(as: "member") {
        loanHistory(first: 10, after: $after) {
          ...LoanSections_history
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
  const { node } = useLazyLoadQuery<membersHistoryQuery>(
    historyQuery,
    page,
    queryOptions(attempt),
  );
  return (
    <LoanHistory
      view="history"
      history={node?.member?.loanHistory}
      isPending={isPending}
      after={page.after}
      onChange={(after) =>
        navigate({ search: (prev) => ({ ...prev, after }), resetScroll: false })
      }
    />
  );
}
