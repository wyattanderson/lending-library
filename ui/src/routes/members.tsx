import { createFileRoute } from "@tanstack/react-router";
import { graphql, useLazyLoadQuery } from "react-relay";
import { Pagination, pageSearch } from "@/components/Pagination";
import type { membersQuery } from "./__generated__/membersQuery.graphql";

export const Route = createFileRoute("/members")({
  validateSearch: pageSearch,
  component: Members,
});

function Members() {
  const { after } = Route.useSearch();
  const navigate = Route.useNavigate();
  const { members } = useLazyLoadQuery<membersQuery>(
    graphql`
      query membersQuery($after: String) {
        members(first: 10, after: $after) {
          edges {
            node {
              id
              name
              status
              activeLoanCount
            }
          }
          pageInfo {
            hasNextPage
            endCursor
          }
        }
      }
    `,
    { after },
  );
  return (
    <>
      <h1 className="mb-6">Members</h1>
      <section className="panel overflow-hidden">
        <table className="data-table">
          <thead>
            <tr>
              <th>Member</th>
              <th>Status</th>
              <th>Active loans</th>
            </tr>
          </thead>
          <tbody>
            {members.edges.map(({ node }) => (
              <tr key={node.id}>
                <td className="font-semibold">{node.name}</td>
                <td className="capitalize">{node.status.toLowerCase()}</td>
                <td>{node.activeLoanCount}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {!members.edges.length && <p className="p-6">No members yet.</p>}
        <Pagination
          pageInfo={members.pageInfo}
          after={after}
          onChange={(after) => navigate({ search: { after } })}
        />
      </section>
    </>
  );
}
