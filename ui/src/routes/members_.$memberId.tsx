import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { Suspense, useState } from "react";
import {
  graphql,
  useFragment,
  useLazyLoadQuery,
  useRefetchableFragment,
} from "react-relay";
import membersArt from "@/art/members.svg";
import { LoanTable } from "@/components/LoanTable";
import { pageSearch } from "@/components/Pagination";
import {
  LoanSection,
  LoanSectionSkeleton,
  LoanHeading,
  LoanHistory,
  LoanError,
} from "@/components/LoanSections";
import { DetailHeader, StatusBadge } from "@/components/DetailHeader";
import type { membersDetailQuery } from "./__generated__/membersDetailQuery.graphql";
import type { members_status$key } from "./__generated__/members_status.graphql";
import type { members_activeSection$key } from "./__generated__/members_activeSection.graphql";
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
            ...members_status
            ...members_activeSection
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
            status={<MemberStatus member={member} />}
          >
            Member ID · {member.id}
          </DetailHeader>
          <div
            key={member.id}
            className="grid items-start gap-6 lg:grid-cols-[1fr_1.75fr]"
          >
            <Suspense fallback={<LoanSectionSkeleton view="active" />}>
              <ActiveLoanSection member={member} />
            </Suspense>
            <LoanSection view="history" after={after}>
              <History member={member} initialAfter={initialAfter} />
            </LoanSection>
          </div>
        </>
      )}
    </>
  );
}

function MemberStatus({ member }: { member: members_status$key }) {
  const { status } = useFragment(
    graphql`
      fragment members_status on Member @throwOnFieldError {
        status
      }
    `,
    member,
  );
  return (
    <StatusBadge
      statusLabel="Membership status"
      status={status === "ACTIVE" ? "Active" : "Suspended"}
      tone={status === "ACTIVE" ? "green" : "red"}
    />
  );
}

function ActiveLoanSection({
  member,
}: {
  member: members_activeSection$key & members_active$key;
}) {
  const { activeLoanCount } = useFragment<members_activeSection$key>(
    graphql`
      fragment members_activeSection on Member @throwOnFieldError {
        activeLoanCount
      }
    `,
    member,
  );
  return (
    <LoanSection view="active" count={activeLoanCount}>
      <ActiveLoans member={member} />
    </LoanSection>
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
