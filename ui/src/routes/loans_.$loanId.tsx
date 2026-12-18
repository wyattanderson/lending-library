import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft, ChevronRight } from "lucide-react";
import { graphql, useLazyLoadQuery } from "react-relay";
import clipboard from "@/art/clipboard.svg";
import members from "@/art/members.svg";
import tools from "@/art/tools.svg";
import { DetailHeader } from "@/components/DetailHeader";
import { LoanActions } from "@/components/LoanActions";
import { pageSearch } from "@/components/Pagination";
import { equipmentFilters, type EquipmentFilters } from "@/lib/equipment";
import { loanDate, loanFilters, type LoanFilter } from "@/lib/loans";
import type { loansDetailQuery } from "./__generated__/loansDetailQuery.graphql";

const sources = ["overview", "member", "equipment"] as const;

type LoanSearch = EquipmentFilters & {
  from?: (typeof sources)[number];
  after?: string;
  filter?: LoanFilter;
  membersAfter?: string;
  equipmentAfter?: string;
};

export const Route = createFileRoute("/loans_/$loanId")({
  validateSearch: (search): LoanSearch => ({
    ...pageSearch(search),
    from: sources.find((source) => source === search.from),
    filter: loanFilters.find((filter) => filter === search.filter),
    membersAfter:
      typeof search.membersAfter === "string" ? search.membersAfter : undefined,
    equipmentAfter:
      typeof search.equipmentAfter === "string"
        ? search.equipmentAfter
        : undefined,
    ...equipmentFilters(search),
  }),
  component: LoanDetail,
});

const backClass =
  "mb-5 inline-flex items-center gap-2 text-sm font-semibold text-primary hover:underline";
const tones = { Active: "amber", Overdue: "red", Returned: "green" } as const;

const time = new Intl.DateTimeFormat("en-US", {
  hour: "numeric",
  minute: "2-digit",
  timeZoneName: "short",
});

function LoanDetail() {
  const { loanId } = Route.useParams();
  const {
    from = "loans",
    after,
    filter,
    membersAfter,
    equipmentAfter,
    ...filters
  } = Route.useSearch();
  const { node } = useLazyLoadQuery<loansDetailQuery>(
    graphql`
      query loansDetailQuery($id: ID!) @throwOnFieldError {
        node(id: $id) {
          ... on Loan @alias(as: "loan") {
            id
            equipment {
              id
              name
              assetTag
            }
            borrower {
              id
              name
            }
            checkedOutAt
            dueAt
            returnedAt
            isOverdue
          }
        }
      }
    `,
    { id: loanId },
  );
  const loan = node?.loan;
  const list = {
    to: "/loans",
    search: from === "loans" ? { filter, after } : {},
  } as const;
  if (!loan)
    return (
      <>
        <Link {...list} className={backClass}>
          <ArrowLeft className="size-4" /> Back to loans
        </Link>
        <h1>Loan not found</h1>
      </>
    );

  const destinations = {
    overview: { to: "/" },
    loans: list,
    member: {
      to: "/members/$memberId",
      params: { memberId: loan.borrower.id },
      search: from === "member" ? { after, membersAfter } : {},
    },
    equipment: {
      to: "/equipment/$equipmentId",
      params: { equipmentId: loan.equipment.id },
      search: from === "equipment" ? { after, equipmentAfter, ...filters } : {},
    },
  } as const;
  const records = [
    {
      label: "Equipment",
      art: tools,
      name: loan.equipment.name,
      detail: loan.equipment.assetTag,
      link: destinations.equipment,
    },
    {
      label: "Borrower",
      art: members,
      name: loan.borrower.name,
      detail: `Member ID · ${loan.borrower.id}`,
      link: destinations.member,
    },
  ];
  const status = loan.returnedAt
    ? "Returned"
    : loan.isOverdue
      ? "Overdue"
      : "Active";
  return (
    <>
      <Link {...destinations[from]} className={backClass}>
        <ArrowLeft className="size-4" /> Back to {from}
      </Link>
      <div className="mb-6 flex flex-wrap items-center justify-between gap-4">
        <DetailHeader
          art={clipboard}
          name="Loan details"
          statusLabel="Loan status"
          status={status}
          tone={tones[status]}
          className="mb-0"
        >
          Loan ID · {loan.id}
        </DetailHeader>
        <LoanActions
          key={loan.id}
          equipment={loan.equipment}
          loan={loan.returnedAt ? null : loan}
        />
      </div>
      <dl
        aria-label="Loan dates"
        className="panel mb-6 grid divide-y px-4 sm:grid-cols-3 sm:divide-x sm:divide-y-0 sm:px-0 sm:py-5"
      >
        <LoanDate label="Checked out" value={loan.checkedOutAt} />
        <LoanDate
          label="Due date"
          value={loan.dueAt}
          overdue={loan.isOverdue}
        />
        <LoanDate label="Return date" value={loan.returnedAt} />
      </dl>
      <div className="grid gap-4 sm:grid-cols-2 sm:gap-6">
        {records.map(({ label, art, name, detail, link }) => (
          <Link
            key={label}
            {...link}
            aria-label={name}
            className="panel group flex items-center gap-4 p-5 transition-colors hover:border-primary/60 sm:p-6"
          >
            <img src={art} alt="" className="w-14 sm:w-16" />
            <div className="min-w-0 wrap-anywhere">
              <h2 className="text-sm font-medium text-muted-foreground">
                {label}
              </h2>
              <p className="text-lg font-semibold group-hover:underline">
                {name}
              </p>
              <p className="text-sm text-muted-foreground">{detail}</p>
            </div>
            <ChevronRight
              aria-hidden
              className="ml-auto size-5 shrink-0 text-primary"
            />
          </Link>
        ))}
      </div>
    </>
  );
}

function LoanDate({
  label,
  value,
  overdue,
}: {
  label: string;
  value?: string | null;
  overdue?: boolean;
}) {
  const date = value ? new Date(value) : null;
  return (
    <div className="flex items-center justify-between gap-4 py-3 text-sm sm:block sm:px-6 sm:py-0">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="text-right sm:mt-1 sm:text-left">
        {date && value ? (
          <time
            dateTime={value}
            className={overdue ? "text-destructive" : undefined}
          >
            <span className="block text-base font-semibold">
              {loanDate.format(date)}
            </span>
            <span className={overdue ? undefined : "text-muted-foreground"}>
              {time.format(date)}
            </span>
          </time>
        ) : (
          <span className="font-medium text-muted-foreground">
            Not returned
          </span>
        )}
      </dd>
    </div>
  );
}
