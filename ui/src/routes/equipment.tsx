import { createFileRoute, Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { graphql, useLazyLoadQuery } from "react-relay";
import { StatusBadge } from "@/components/DetailHeader";
import { Button } from "@/components/ui/button";
import {
  PaginatedTable,
  pageSearch,
  useDeferredPage,
} from "@/components/Pagination";
import {
  availability,
  availabilityFilters,
  equipmentFilters,
  type EquipmentFilters,
} from "@/lib/equipment";
import type { equipmentQuery } from "./__generated__/equipmentQuery.graphql";

export const Route = createFileRoute("/equipment")({
  validateSearch: (search) => ({
    ...pageSearch(search),
    ...equipmentFilters(search),
  }),
  component: Equipment,
});

const query = graphql`
  query equipmentQuery(
    $q: String
    $categoryId: ID
    $availability: EquipmentAvailability
    $after: String
  ) {
    categories {
      id
      name
    }
    equipment(
      search: $q
      categoryId: $categoryId
      availability: $availability
      first: 10
      after: $after
    ) {
      edges {
        node {
          id
          assetTag
          name
          category {
            name
          }
          condition
          availability
          currentLoan {
            borrower {
              name
            }
          }
        }
      }
      pageInfo {
        hasNextPage
        endCursor
      }
    }
  }
`;

const control = "min-w-0 rounded-lg border bg-card px-3 py-2 text-sm";

function Equipment() {
  const search = Route.useSearch();
  const { page, isPending } = useDeferredPage(query, search);
  const { after, ...filters } = page;
  const navigate = Route.useNavigate();
  const { equipment, categories } = useLazyLoadQuery<equipmentQuery>(
    query,
    page,
  );
  function update(change: EquipmentFilters) {
    navigate({ search: { ...search, ...change, after: undefined } });
  }
  return (
    <>
      <div className="page-heading">
        <h1>Equipment</h1>
        <form
          role="search"
          className="grid w-full grid-cols-2 gap-2 sm:flex sm:flex-wrap lg:w-auto"
          onSubmit={(event) => {
            event.preventDefault();
            const q = String(new FormData(event.currentTarget).get("q")).trim();
            update({ q: q || undefined });
          }}
        >
          <div className="col-span-2 flex flex-1 gap-2">
            <input
              key={search.q}
              type="search"
              name="q"
              aria-label="Name or asset tag"
              placeholder="Name or asset tag"
              className={control + " flex-1"}
              defaultValue={search.q}
            />
            <Button disabled={isPending}>Search</Button>
          </div>
          <select
            aria-label="Category"
            className={control + " sm:max-w-52"}
            value={search.categoryId ?? ""}
            onChange={(event) =>
              update({ categoryId: event.target.value || undefined })
            }
          >
            <option value="">All categories</option>
            {categories.map(({ id, name }) => (
              <option key={id} value={id}>
                {name}
              </option>
            ))}
          </select>
          <select
            aria-label="Availability"
            className={control}
            value={search.availability ?? ""}
            onChange={(event) =>
              update({
                availability: availabilityFilters.find(
                  (value) => value === event.target.value,
                ),
              })
            }
          >
            <option value="">All availability</option>
            {availabilityFilters.map((value) => (
              <option key={value} value={value}>
                {availability[value].status}
              </option>
            ))}
          </select>
        </form>
      </div>
      <PaginatedTable
        isPending={isPending}
        pageInfo={equipment.pageInfo}
        after={after}
        onChange={(after) => navigate({ search: { ...filters, after } })}
      >
        <table className="data-table wrap-anywhere">
          <thead>
            <tr>
              <th>Equipment</th>
              <th className="hidden sm:table-cell">Category</th>
              <th>Availability</th>
              <th className="hidden md:table-cell">Current borrower</th>
              <th className="w-8">
                <span className="sr-only">Details</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {equipment.edges.map(({ node }) => (
              <tr key={node.id} className="relative hover:bg-muted/60">
                <td>
                  <Link
                    to="/equipment/$equipmentId"
                    params={{ equipmentId: node.id }}
                    search={{ ...filters, equipmentAfter: after }}
                    className="font-semibold after:absolute after:inset-0 hover:underline"
                  >
                    {node.name}
                  </Link>
                  <span className="block text-xs text-muted-foreground">
                    {node.assetTag}
                    <span className="sm:hidden"> · {node.category.name}</span>
                  </span>
                </td>
                <td className="hidden sm:table-cell">{node.category.name}</td>
                <td>
                  <StatusBadge
                    statusLabel="Availability"
                    {...availability[node.availability]}
                  />
                  {node.currentLoan && (
                    <span className="mt-1 block text-xs text-muted-foreground md:hidden">
                      {node.currentLoan.borrower.name}
                    </span>
                  )}
                </td>
                <td className="hidden md:table-cell">
                  {node.currentLoan?.borrower.name ?? "—"}
                </td>
                <td>
                  <ChevronRight
                    aria-hidden
                    className="size-4 text-muted-foreground"
                  />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!equipment.edges.length && (
          <p className="p-6">No matching equipment.</p>
        )}
      </PaginatedTable>
    </>
  );
}
