import {
  Environment,
  Network,
  RecordSource,
  ROOT_ID,
  Store,
  type FetchFunction,
} from "relay-runtime";

const fetchGraphQL: FetchFunction = async (operation, variables) => {
  const response = await fetch(new URL("/graphql", window.location.origin), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      query: operation.text,
      operationName: operation.name,
      variables,
    }),
  });
  if (!response.ok)
    throw new Error(`GraphQL request failed (${response.status})`);
  return response.json();
};

export function createEnvironment() {
  return new Environment({
    network: Network.create(fetchGraphQL),
    store: new Store(new RecordSource()),
    missingFieldHandlers: [
      {
        kind: "linked",
        // Directory results populate Member records but not Query.member(id).
        handle(field, parent, { id }, store) {
          if (
            parent?.getDataID() === ROOT_ID &&
            field.name === "member" &&
            typeof id === "string" &&
            store.get(id)?.getType() === "Member"
          )
            return id;
        },
      },
    ],
  });
}
