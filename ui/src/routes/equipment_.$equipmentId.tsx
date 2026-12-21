import { createFileRoute, Link } from "@tanstack/react-router";
import { ArrowLeft } from "lucide-react";
import { Suspense, useState } from "react";
import {
  graphql,
  useFragment,
  useLazyLoadQuery,
  useRefetchableFragment,
} from "react-relay";
import {
  availability,
  equipmentFilters,
  type EquipmentFilters,
} from "@/lib/equipment";
import toolsArt from "@/art/tools.svg";
import { DetailHeader, StatusBadge } from "@/components/DetailHeader";
import { LoanActions } from "@/components/LoanActions";
import {
  LoanHeading,
  LoanHistory,
  LoanSection,
  LoanError,
} from "@/components/LoanSections";
import { LoanTable } from "@/components/LoanTable";
import { pageSearch } from "@/components/Pagination";
import type { equipmentDetailQuery } from "./__generated__/equipmentDetailQuery.graphql";
import type { equipment_status$key } from "./__generated__/equipment_status.graphql";
import type {
  equipment_details$data,
  equipment_details$key,
} from "./__generated__/equipment_details.graphql";
import type { equipment_current$key } from "./__generated__/equipment_current.graphql";
import type { equipment_history$key } from "./__generated__/equipment_history.graphql";
import type { equipmentHistoryQuery } from "./__generated__/equipmentHistoryQuery.graphql";
import { deferredQueryOptions } from "@/lib/relay";

export const Route = createFileRoute("/equipment_/$equipmentId")({
  validateSearch: (
    search,
  ): EquipmentFilters & {
    after?: string;
    equipmentAfter?: string;
  } => ({
    ...pageSearch(search),
    equipmentAfter:
      typeof search.equipmentAfter === "string"
        ? search.equipmentAfter
        : undefined,
    ...equipmentFilters(search),
  }),
  remountDeps: ({ params }) => params.equipmentId,
  component: EquipmentDetail,
});

const conditions = {
  SERVICEABLE: "Serviceable",
  UNDER_MAINTENANCE: "Under maintenance",
  "%future added value": "Unknown",
};

function EquipmentDetail() {
  const { equipmentId } = Route.useParams();
  const { equipmentAfter, after, ...filters } = Route.useSearch();
  // Later cursor changes refetch only the history fragment.
  const [initialAfter] = useState(after);
  const { node } = useLazyLoadQuery<equipmentDetailQuery>(
    graphql`
      query equipmentDetailQuery($id: ID!, $after: String) @throwOnFieldError {
        node(id: $id) {
          ... on Equipment @alias(as: "item") {
            id
            name
            ...equipment_status
            ...equipment_details
            ...equipment_current @defer
            ...equipment_history @defer
          }
        }
      }
    `,
    { id: equipmentId, after: initialAfter },
    deferredQueryOptions,
  );
  const item = node?.item;

  return (
    <>
      <Link
        to="/equipment"
        search={{ ...filters, after: equipmentAfter }}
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
            status={<EquipmentStatus item={item} />}
          >
            Equipment ID · {item.id}
          </DetailHeader>
          <Suspense
            fallback={
              <div
                role="status"
                className="panel h-20 motion-safe:animate-pulse"
              >
                <span className="sr-only">Loading equipment details…</span>
              </div>
            }
          >
            <EquipmentDetails item={item} initialAfter={initialAfter} />
          </Suspense>
        </>
      )}
    </>
  );
}

function EquipmentStatus({ item }: { item: equipment_status$key }) {
  const data = useFragment(
    graphql`
      fragment equipment_status on Equipment @throwOnFieldError {
        availability
      }
    `,
    item,
  );
  return (
    <StatusBadge
      statusLabel="Availability"
      {...availability[data.availability]}
    />
  );
}

function EquipmentDetails({
  item: itemRef,
  initialAfter,
}: {
  item: equipment_details$key & equipment_current$key & equipment_history$key;
  initialAfter?: string;
}) {
  const { after } = Route.useSearch();
  const item = useFragment<equipment_details$key>(
    graphql`
      fragment equipment_details on Equipment @throwOnFieldError {
        id
        name
        assetTag
        category {
          name
        }
        condition
        availability
      }
    `,
    itemRef,
  );
  return (
    <>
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
          <CurrentLoan item={itemRef} equipment={item} />
        </LoanSection>
        <LoanSection view="equipmentHistory" after={after}>
          <History item={itemRef} initialAfter={initialAfter} />
        </LoanSection>
      </div>
    </>
  );
}

function CurrentLoan({
  item,
  equipment,
}: {
  item: equipment_current$key;
  equipment: equipment_details$data;
}) {
  const { after } = Route.useSearch();
  const [data, refetch] = useRefetchableFragment(
    graphql`
      fragment equipment_current on Equipment
      @refetchable(queryName: "equipmentCurrentLoanQuery") {
        currentLoan @catch(to: RESULT) {
          id
          dueAt
          borrower {
            name
          }
          ...LoanTable_loan
        }
      }
    `,
    item,
  );
  if (!data.currentLoan.ok || data.currentLoan.value === undefined)
    return (
      <LoanError
        view="current"
        onRetry={() => refetch({}, { fetchPolicy: "network-only" })}
      />
    );
  const edges = data.currentLoan.value
    ? [{ node: data.currentLoan.value }]
    : [];
  return (
    <div className="panel">
      <LoanHeading view="current" count={edges.length} />
      <LoanTable edges={edges} view="current" />
      <div className="px-4 not-empty:pb-5 sm:px-6">
        <LoanActions
          equipment={equipment}
          loan={data.currentLoan.value}
          canCheckOut={equipment.availability === "AVAILABLE"}
          after={after}
        />
      </div>
    </div>
  );
}

function History({
  item,
  initialAfter,
}: {
  item: equipment_history$key;
  initialAfter?: string;
}) {
  const navigate = Route.useNavigate();
  const { after } = Route.useSearch();
  const [data, refetch] = useRefetchableFragment<
    equipmentHistoryQuery,
    equipment_history$key
  >(
    graphql`
      fragment equipment_history on Equipment
      @refetchable(queryName: "equipmentHistoryQuery") {
        loanHistory(first: 10, after: $after) {
          ...LoanSections_history
        }
      }
    `,
    item,
  );
  return (
    <LoanHistory
      view="equipmentHistory"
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
