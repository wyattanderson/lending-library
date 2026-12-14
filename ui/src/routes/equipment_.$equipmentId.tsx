import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { graphql, useLazyLoadQuery } from "react-relay";
import toolsArt from "@/art/tools.svg";
import { DetailHeader } from "@/components/DetailHeader";
import {
  LoanHeading,
  LoanHistory,
  LoanSection,
  queryOptions,
} from "@/components/LoanSections";
import { LoanTable } from "@/components/LoanTable";
import { pageSearch, useDeferredPage } from "@/components/Pagination";
import type { equipmentDetailQuery } from "./__generated__/equipmentDetailQuery.graphql";
import type { equipmentCurrentLoanQuery } from "./__generated__/equipmentCurrentLoanQuery.graphql";
import type { equipmentHistoryQuery } from "./__generated__/equipmentHistoryQuery.graphql";

export const Route = createFileRoute("/equipment_/$equipmentId")({
  validateSearch: (
    search,
  ): {
    after?: string;
    equipmentAfter?: string;
    q?: string;
  } => ({
    ...pageSearch(search),
    equipmentAfter:
      typeof search.equipmentAfter === "string"
        ? search.equipmentAfter
        : undefined,
    q: typeof search.q === "string" ? search.q : undefined,
  }),
  component: EquipmentDetail,
});

const availability = {
  AVAILABLE: { status: "Available", tone: "green" },
  ON_LOAN: { status: "On loan", tone: "amber" },
  UNDER_MAINTENANCE: { status: "Under maintenance", tone: "red" },
  "%future added value": { status: "Unknown", tone: "amber" },
} as const;

const conditions = {
  SERVICEABLE: "Serviceable",
  UNDER_MAINTENANCE: "Under maintenance",
  "%future added value": "Unknown",
};

function EquipmentDetail() {
  const { equipmentId } = Route.useParams();
  const { equipmentAfter, q, after } = Route.useSearch();
  const { node } = useLazyLoadQuery<equipmentDetailQuery>(
    graphql`
      query equipmentDetailQuery($id: ID!) @throwOnFieldError {
        node(id: $id) {
          ... on Equipment @alias(as: "item") {
            id
            assetTag
            name
            category {
              name
            }
            condition
            availability
          }
        }
      }
    `,
    { id: equipmentId },
  );
  const item = node?.item;

  return (
    <>
      <Link
        to="/equipment"
        search={{ q, after: equipmentAfter }}
        className="mb-5 inline-flex items-center gap-2 text-sm font-semibold text-primary hover:underline"
      >
        <ArrowLeft className="size-4" /> Back to equipment
      </Link>
      {!item ? (
        <h1>Equipment not found</h1>
      ) : (
        <>
          <DetailHeader
            art={toolsArt}
            name={item.name}
            statusLabel="Availability"
            {...availability[item.availability]}
          >
            Equipment ID · {item.id}
          </DetailHeader>
          <dl
            aria-label="Equipment details"
            className="panel mb-6 grid divide-y px-4 sm:grid-cols-3 sm:divide-x sm:divide-y-0 sm:px-0 sm:py-5"
          >
            {[
              ["Asset tag", item.assetTag],
              ["Category", item.category.name],
              ["Condition", conditions[item.condition]],
            ].map(([label, value]) => (
              <div
                key={label}
                className="flex justify-between gap-4 py-3 text-sm sm:block sm:px-6 sm:py-0"
              >
                <dt className="shrink-0 text-muted-foreground">{label}</dt>
                <dd className="text-right font-semibold wrap-anywhere sm:mt-1 sm:text-left">
                  {value}
                </dd>
              </div>
            ))}
          </dl>
          <div
            key={item.id}
            className="grid items-start gap-6 lg:grid-cols-[1fr_1.75fr]"
          >
            <LoanSection
              view="current"
              count={item.availability === "ON_LOAN" ? 1 : 0}
            >
              {(attempt) => <CurrentLoan id={item.id} attempt={attempt} />}
            </LoanSection>
            <LoanSection view="equipmentHistory" after={after}>
              {(attempt) => (
                <History id={item.id} after={after} attempt={attempt} />
              )}
            </LoanSection>
          </div>
        </>
      )}
    </>
  );
}

function CurrentLoan({ id, attempt }: { id: string; attempt: number }) {
  const { node } = useLazyLoadQuery<equipmentCurrentLoanQuery>(
    graphql`
      query equipmentCurrentLoanQuery($id: ID!) @throwOnFieldError {
        node(id: $id) {
          ... on Equipment @alias(as: "item") {
            condition
            availability
            currentLoan {
              id
              ...LoanTable_loan
            }
          }
        }
      }
    `,
    { id },
    queryOptions(attempt),
  );
  const item = node?.item;
  if (!item) throw new Error("Current loan unavailable");
  const edges = item.currentLoan ? [{ node: item.currentLoan }] : [];
  return (
    <div className="panel">
      <LoanHeading view="current" count={edges.length} />
      <LoanTable edges={edges} view="current" />
    </div>
  );
}

const historyQuery = graphql`
  query equipmentHistoryQuery($id: ID!, $after: String) {
    node(id: $id) {
      ... on Equipment @alias(as: "item") {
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
  const { node } = useLazyLoadQuery<equipmentHistoryQuery>(
    historyQuery,
    page,
    queryOptions(attempt),
  );
  return (
    <LoanHistory
      view="equipmentHistory"
      history={node?.item?.loanHistory}
      isPending={isPending}
      after={page.after}
      onChange={(after) =>
        navigate({ search: (prev) => ({ ...prev, after }), resetScroll: false })
      }
    />
  );
}
