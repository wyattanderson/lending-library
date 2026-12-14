import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { useState } from "react";
import { graphql, useLazyLoadQuery, useRefetchableFragment } from "react-relay";
import membersArt from "@/art/members.svg";
import { LoanTable } from "@/components/LoanTable";
import { pageSearch } from "@/components/Pagination";
import {
  LoanSection,
  LoanHeading,
  LoanHistory,
  LoanError,
} from "@/components/LoanSections";
import { DetailHeader } from "@/components/DetailHeader";
import type { membersDetailQuery } from "./__generated__/membersDetailQuery.graphql";
import type { members_active$key } from "./__generated__/members_active.graphql";
import type { members_history$key } from "./__generated__/members_history.graphql";
import type { membersHistoryQuery } from "./__generated__/membersHistoryQuery.graphql";
import { deferredQueryOptions } from "@/lib/relay";

export const Route = createFileRoute("/members_/$memberId")({
  validateSearch: (search): { after?: string; membersAfter?: string } => ({
    ...pageSearch(search),
    membersAfter:
      typeof search.membersAfter === "string" ? search.membersAfter : undefined,
  }),
  remountDeps: ({ params }) => params.memberId,
  component: MemberDetail,
});

function MemberDetail() {
  const { memberId } = Route.useParams();
  const { membersAfter, after } = Route.useSearch();
  // Later cursor changes refetch only the history fragment.
  const [initialAfter] = useState(after);
  const { node } = useLazyLoadQuery<membersDetailQuery>(
    graphql`
      query membersDetailQuery($id: ID!, $after: String) @throwOnFieldError {
        node(id: $id) {
          ... on Member @alias(as: "member") {
            id
            name
            status
            activeLoanCount
            ...members_active @defer
            ...members_history @defer
          }
        }
      }
    `,
    { id: memberId, after: initialAfter },
    deferredQueryOptions,
  );
  const member = node?.member;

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
            <LoanSection view="active" count={member.activeLoanCount}>
              <ActiveLoans member={member} />
            </LoanSection>
            <LoanSection view="history" after={after}>
              <History member={member} initialAfter={initialAfter} />
            </LoanSection>
          </div>
        </>
      )}
    </>
  );
}

function ActiveLoans({ member }: { member: members_active$key }) {
  const [data, refetch] = useRefetchableFragment(
    graphql`
      fragment members_active on Member
      @refetchable(queryName: "membersActiveLoansQuery") {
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
    `,
    member,
  );
  if (!data.activeLoans)
    return (
      <LoanError
        view="active"
        onRetry={() => refetch({}, { fetchPolicy: "network-only" })}
      />
    );
  const { edges, totalCount } = data.activeLoans;
  return (
    <div className="panel">
      <LoanHeading view="active" count={totalCount} />
      <LoanTable edges={edges} view="active" />
    </div>
  );
}

function History({
  member,
  initialAfter,
}: {
  member: members_history$key;
  initialAfter?: string;
}) {
  const navigate = Route.useNavigate();
  const { after } = Route.useSearch();
  const [data, refetch] = useRefetchableFragment<
    membersHistoryQuery,
    members_history$key
  >(
    graphql`
      fragment members_history on Member
      @refetchable(queryName: "membersHistoryQuery") {
        loanHistory(first: 10, after: $after) {
          ...LoanSections_history
        }
      }
    `,
    member,
  );
  return (
    <LoanHistory
      view="history"
      history={data.loanHistory}
      refetch={refetch}
      initialAfter={initialAfter}
      after={after}
      onChange={(after) =>
        navigate({ search: (prev) => ({ ...prev, after }), resetScroll: false })
      }
    />
  );
}
