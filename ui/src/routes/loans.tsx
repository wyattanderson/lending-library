import { createFileRoute, Link } from "@tanstack/react-router";
import { graphql, useLazyLoadQuery } from "react-relay";
import { LoanTable } from "@/components/LoanTable";
import { Pagination, pageSearch } from "@/components/Pagination";
import type { loansQuery } from "./__generated__/loansQuery.graphql";

const filters = ["ALL", "ACTIVE", "OVERDUE", "RETURNED"] as const;
type Filter = (typeof filters)[number];

export const Route = createFileRoute("/loans")({
  validateSearch: (search): { filter?: Filter; after?: string } => ({
    ...pageSearch(search),
    filter: filters.find((filter) => filter === search.filter),
  }),
  component: Loans,
});

function Loans() {
  const { filter = "ALL", after } = Route.useSearch();
  const navigate = Route.useNavigate();
  const { loans } = useLazyLoadQuery<loansQuery>(
    graphql`
      query loansQuery($filter: LoanFilter!, $after: String) {
        loans(filter: $filter, first: 10, after: $after) {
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
    `,
    { filter, after },
  );
  return (
    <>
      <div className="page-heading">
        <h1>Loans</h1>
        <nav aria-label="Filter loans" className="flex gap-1 text-sm">
          {filters.map((value) => (
            <Link
              key={value}
              to="/loans"
              search={{ filter: value }}
              className={`rounded-lg px-2 sm:px-3 py-2 font-medium capitalize ${filter === value ? "bg-primary text-white" : "hover:bg-muted"}`}
            >
              {value.toLowerCase()}
            </Link>
          ))}
        </nav>
      </div>
      <section className="panel overflow-hidden">
        <LoanTable edges={loans.edges} />
        <Pagination
          pageInfo={loans.pageInfo}
          after={after}
          onChange={(after) => navigate({ search: { filter, after } })}
        />
      </section>
    </>
  );
}
