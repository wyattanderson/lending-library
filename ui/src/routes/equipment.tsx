import { createFileRoute, Link } from "@tanstack/react-router";
import { ChevronRight } from "lucide-react";
import { graphql, useLazyLoadQuery } from "react-relay";
import { Button } from "@/components/ui/button";
import {
  PaginatedTable,
  pageSearch,
  useDeferredPage,
} from "@/components/Pagination";
import type { equipmentQuery } from "./__generated__/equipmentQuery.graphql";

export const Route = createFileRoute("/equipment")({
  validateSearch: (search): { q?: string; after?: string } => ({
    ...pageSearch(search),
    q: typeof search.q === "string" ? search.q : undefined,
  }),
  component: Equipment,
});

const query = graphql`
  query equipmentQuery($q: String, $after: String) {
    equipment(search: $q, first: 10, after: $after) {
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
        }
      }
      pageInfo {
        hasNextPage
        endCursor
      }
    }
  }
`;

function Equipment() {
  const { page, isPending } = useDeferredPage(query, Route.useSearch());
  const { q, after } = page;
  const navigate = Route.useNavigate();
  const { equipment } = useLazyLoadQuery<equipmentQuery>(query, page);
  return (
    <>
      <div className="page-heading">
        <h1>Equipment</h1>
        <form
          role="search"
          className="flex gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            const q = String(new FormData(event.currentTarget).get("q")).trim();
            navigate({ search: { q: q || undefined } });
          }}
        >
          <input
            key={q}
            type="search"
            name="q"
            aria-label="Name or asset tag"
            placeholder="Name or asset tag"
            className="min-w-0 rounded-lg border bg-card px-3 py-2 text-sm"
            defaultValue={q}
          />
          <Button disabled={isPending}>Search</Button>
        </form>
      </div>
      <PaginatedTable
        isPending={isPending}
        pageInfo={equipment.pageInfo}
        after={after}
        onChange={(after) => navigate({ search: { q, after } })}
      >
        <table className="data-table">
          <thead>
            <tr>
              <th>Equipment</th>
              <th className="hidden sm:table-cell">Category</th>
              <th>Availability</th>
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
                    search={{ q, equipmentAfter: after }}
                    className="font-semibold after:absolute after:inset-0 hover:underline"
                  >
                    {node.name}
                  </Link>
                  <span className="block font-normal text-xs text-muted-foreground">
                    {node.assetTag}
                  </span>
                </td>
                <td className="hidden sm:table-cell">{node.category.name}</td>
                <td className="first-letter:uppercase">
                  {node.availability.toLowerCase().replaceAll("_", " ")}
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
