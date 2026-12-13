import { LoaderCircle } from "lucide-react";
import { useDeferredValue, type ReactNode } from "react";
import { useRelayEnvironment } from "react-relay";
import {
  createOperationDescriptor,
  getRequest,
  type GraphQLTaggedNode,
  type Variables,
} from "relay-runtime";
import { Button } from "./ui/button";

type PageInfo = { hasNextPage: boolean; endCursor?: string | null };

export function useDeferredPage<T extends Variables>(
  query: GraphQLTaggedNode,
  search: T,
) {
  const environment = useRelayEnvironment();
  const deferred = useDeferredValue(search);
  // Match Relay's store-or-network policy so cached pages render immediately.
  const isPending =
    deferred !== search &&
    environment.check(createOperationDescriptor(getRequest(query), search))
      .status !== "available";
  return { page: isPending ? deferred : search, isPending };
}

export function PaginatedTable({
  children,
  pageInfo,
  after,
  isPending,
  onChange,
}: {
  children: ReactNode;
  pageInfo: PageInfo;
  after?: string;
  isPending: boolean;
  onChange: (after?: string) => void;
}) {
  return (
    <section className="panel overflow-hidden">
      <div className="relative">
        <div aria-busy={isPending} inert={isPending}>
          {children}
        </div>
        {isPending && (
          <div
            role="status"
            className="absolute inset-0 grid place-items-center bg-card/65"
          >
            <span className="flex items-center gap-2 rounded-full border bg-card px-4 py-2 text-sm font-medium shadow-sm">
              <LoaderCircle
                aria-hidden
                className="size-4 text-primary motion-safe:animate-spin"
              />
              Loading…
            </span>
          </div>
        )}
      </div>
      {(after || pageInfo.hasNextPage) && (
        <nav
          aria-label="Pagination"
          className="flex justify-between border-t p-4"
        >
          <Button
            variant="outline"
            disabled={isPending || !after}
            onClick={() => onChange()}
          >
            First page
          </Button>
          <Button
            variant="outline"
            disabled={isPending || !pageInfo.hasNextPage}
            onClick={() => onChange(pageInfo.endCursor ?? undefined)}
          >
            Next page
          </Button>
        </nav>
      )}
    </section>
  );
}

export function pageSearch({ after }: Record<string, unknown>): {
  after?: string;
} {
  return { after: typeof after === "string" ? after : undefined };
}
