import { Button } from "./ui/button";

type PageInfo = { hasNextPage: boolean; endCursor?: string | null };

export function Pagination({
  pageInfo,
  after,
  onChange,
}: {
  pageInfo: PageInfo;
  after?: string;
  onChange: (after?: string) => void;
}) {
  if (!after && !pageInfo.hasNextPage) return null;
  return (
    <nav aria-label="Pagination" className="flex justify-between border-t p-4">
      <Button variant="outline" disabled={!after} onClick={() => onChange()}>
        First page
      </Button>
      <Button
        variant="outline"
        disabled={!pageInfo.hasNextPage}
        onClick={() => onChange(pageInfo.endCursor ?? undefined)}
      >
        Next page
      </Button>
    </nav>
  );
}

export function pageSearch({ after }: Record<string, unknown>): {
  after?: string;
} {
  return { after: typeof after === "string" ? after : undefined };
}
