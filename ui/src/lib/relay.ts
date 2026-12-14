import {
  Environment,
  Network,
  RecordSource,
  ROOT_ID,
  Store,
  type FetchFunction,
} from "relay-runtime";
import queries from "../../dist/queries.json";

// Vite drops the document map from production builds.
const documents: Record<string, string> = queries;

const fetchGraphQL: FetchFunction = async (operation, variables) => {
  if (!operation.id) throw new Error(`Missing Relay ID for ${operation.name}`);
  const document = import.meta.env.DEV
    ? { query: documents[operation.id] }
    : {
        extensions: {
          persistedQuery: { version: 1, sha256Hash: operation.id },
        },
      };
  const response = await fetch(new URL("/graphql", window.location.origin), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      ...document,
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
        // Query.node(id) refers to the same globally identified record on every path.
        handle(field, parent, { id }) {
          if (
            parent?.getDataID() === ROOT_ID &&
            field.name === "node" &&
            typeof id === "string"
          )
            return id;
        },
      },
    ],
  });
}
