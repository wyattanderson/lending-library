import { createFileRoute } from "@tanstack/react-router";
import { graphql, useLazyLoadQuery } from "react-relay";
import {
  PaginatedTable,
  pageSearch,
  useDeferredPage,
} from "@/components/Pagination";
import type { membersQuery } from "./__generated__/membersQuery.graphql";

export const Route = createFileRoute("/members")({
  validateSearch: pageSearch,
  component: Members,
});

const query = graphql`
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
`;

function Members() {
  const { page, isPending } = useDeferredPage(query, Route.useSearch());
  const { after } = page;
  const navigate = Route.useNavigate();
  const { members } = useLazyLoadQuery<membersQuery>(query, page);
  return (
    <>
      <h1 className="mb-6">Members</h1>
      <PaginatedTable
        isPending={isPending}
        pageInfo={members.pageInfo}
        after={after}
        onChange={(after) => navigate({ search: { after } })}
      >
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
      </PaginatedTable>
    </>
  );
}
