import { createFileRoute } from "@tanstack/react-router";
import { graphql, useLazyLoadQuery } from "react-relay";
import { Button } from "@/components/ui/button";
import { Pagination, pageSearch } from "@/components/Pagination";
import type { equipmentQuery } from "./__generated__/equipmentQuery.graphql";

export const Route = createFileRoute("/equipment")({
  validateSearch: (search): { q?: string; after?: string } => ({
    ...pageSearch(search),
    q: typeof search.q === "string" ? search.q : undefined,
  }),
  component: Equipment,
});

function Equipment() {
  const { q, after } = Route.useSearch();
  const navigate = Route.useNavigate();
  const { equipment } = useLazyLoadQuery<equipmentQuery>(
    graphql`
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
              availability
            }
          }
          pageInfo {
            hasNextPage
            endCursor
          }
        }
      }
    `,
    { q, after },
  );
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
          <Button>Search</Button>
        </form>
      </div>
      <section className="panel overflow-hidden">
        <table className="data-table">
          <thead>
            <tr>
              <th>Equipment</th>
              <th className="hidden sm:table-cell">Category</th>
              <th>Availability</th>
            </tr>
          </thead>
          <tbody>
            {equipment.edges.map(({ node }) => (
              <tr key={node.id}>
                <td className="font-semibold">
                  {node.name}
                  <span className="block font-normal text-xs text-muted-foreground">
                    {node.assetTag}
                  </span>
                </td>
                <td className="hidden sm:table-cell">{node.category.name}</td>
                <td className="first-letter:uppercase">
                  {node.availability.toLowerCase().replaceAll("_", " ")}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {!equipment.edges.length && (
          <p className="p-6">No matching equipment.</p>
        )}
        <Pagination
          pageInfo={equipment.pageInfo}
          after={after}
          onChange={(after) => navigate({ search: { q, after } })}
        />
      </section>
    </>
  );
}
