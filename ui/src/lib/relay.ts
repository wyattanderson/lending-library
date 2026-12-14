import { meros } from "meros/browser";
import {
  Environment,
  Network,
  Observable,
  type EnvironmentConfig,
  type GraphQLResponse,
  type GraphQLSingularResponse,
  type GraphQLResponseWithData,
  RecordSource,
  ROOT_ID,
  Store,
  type FetchFunction,
} from "relay-runtime";
import queries from "../../dist/queries.json";

// Vite drops the document map from production builds.
const documents: Record<string, string> = queries;

export const deferredQueryOptions = {
  networkCacheConfig: { metadata: { defer: true } },
};

type Part = (
  GraphQLSingularResponse | { incremental: GraphQLResponseWithData[] }
) & { hasNext?: boolean };

async function readResponse(
  response: Response,
  next: (value: GraphQLResponse) => void,
) {
  if (!response.ok)
    throw new Error(`GraphQL request failed (${response.status})`);
  const parts = await meros<Part>(response);
  if (parts instanceof Response) {
    next(await parts.json());
    return;
  }

  let pending = true;
  for await (const part of parts) {
    if (!part.json) throw new Error("Invalid GraphQL response part");
    const body: Part = part.body;
    pending = body.hasNext === true;
    if ("incremental" in body) {
      // gqlgen batches patches and reports errors from the operation root.
      // Relay normalizes each patch relative to the deferred fragment.
      for (const patch of body.incremental) {
        const path = patch.path;
        if (path && patch.errors) {
          for (const error of patch.errors) {
            if (path.every((key, i) => error.path?.[i] === key))
              error.path = error.path?.slice(path.length);
          }
        }
        next(patch);
      }
    } else {
      next(body);
    }
  }
  if (pending) throw new Error("Incomplete GraphQL response");
}

const fetchGraphQL: FetchFunction = (operation, variables, config) => {
  if (!operation.id) throw new Error(`Missing Relay ID for ${operation.name}`);
  const document = import.meta.env.DEV
    ? { query: documents[operation.id] }
    : {
        extensions: {
          persistedQuery: { version: 1, sha256Hash: operation.id },
        },
      };
  return Observable.create<GraphQLResponse>((sink) => {
    const controller = new AbortController();
    fetch(new URL("/graphql", window.location.origin), {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Accept: config.metadata?.defer
          ? "multipart/mixed; deferSpec=20220824, application/json"
          : "application/json",
      },
      body: JSON.stringify({
        ...document,
        operationName: operation.name,
        variables,
      }),
      signal: controller.signal,
    })
      .then((response) => readResponse(response, sink.next))
      .then(
        () => sink.complete(),
        (error) => {
          if (!sink.closed) sink.error(error);
        },
      );
    return () => controller.abort();
  });
};

export function createEnvironment() {
  // gqlgen omits fields such as id already sent in the initial payload.
  const config: EnvironmentConfig & { deferDeduplicatedFields: boolean } = {
    deferDeduplicatedFields: true,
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
  };
  return new Environment(config);
}
