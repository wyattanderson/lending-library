import { Search } from "lucide-react";
import { useEffect, useId, useState } from "react";
import { fetchQuery, graphql, useRelayEnvironment } from "react-relay";
import type { MemberPickerQuery } from "./__generated__/MemberPickerQuery.graphql";

const query = graphql`
  query MemberPickerQuery($search: String!) @throwOnFieldError {
    loanLimit
    members(search: $search, first: 20) {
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
      }
    }
  }
`;

type Results = MemberPickerQuery["response"];
export type Borrower = Results["members"]["edges"][number]["node"];

function restriction(member: Borrower, limit: number) {
  if (member.status !== "ACTIVE") return "Suspended";
  if (member.activeLoanCount >= limit) return "Loan limit reached";
}

export function MemberPicker({
  selected,
  onChange,
}: {
  selected: Borrower | null;
  onChange: (member: Borrower | null) => void;
}) {
  const environment = useRelayEnvironment();
  const id = useId();
  const [text, setText] = useState("");
  const [focused, setFocused] = useState(false);
  const [active, setActive] = useState(-1);
  const [result, setResult] = useState<Results | null>();
  const search = text.trim();
  const open = focused && !selected && !!search;

  useEffect(() => {
    if (!open) return;
    let subscription: { unsubscribe(): void } | undefined;
    const timer = setTimeout(() => {
      subscription = fetchQuery<MemberPickerQuery>(environment, query, {
        search,
      }).subscribe({
        next: setResult,
        error: () => setResult(null),
      });
    }, 180);
    return () => {
      clearTimeout(timer);
      subscription?.unsubscribe();
    };
  }, [open, environment, search]);

  const options =
    result?.members.edges.map(({ node }) => ({
      member: node,
      reason: restriction(node, result.loanLimit),
    })) ?? [];

  function select(member: Borrower) {
    setResult(undefined);
    setActive(-1);
    setText(member.name);
    onChange(member);
  }

  return (
    <div>
      <label htmlFor={id} className="block text-sm font-semibold">
        Member
      </label>
      <div className="relative mt-2">
        <Search
          aria-hidden
          className="absolute top-3 left-3 size-4 text-muted-foreground"
        />
        <input
          id={id}
          className="w-full rounded-lg border py-2 pr-3 pl-10"
          role="combobox"
          aria-autocomplete="list"
          aria-expanded={open}
          aria-controls={open ? id + "-list" : undefined}
          aria-activedescendant={
            open && active >= 0 ? id + "-" + active : undefined
          }
          autoComplete="off"
          placeholder="Search by name or member ID"
          value={text}
          onFocus={(event) => {
            if (selected) event.currentTarget.select();
            setFocused(true);
          }}
          onBlur={() => {
            setResult(undefined);
            setFocused(false);
            setActive(-1);
          }}
          onClick={(event) => {
            if (selected) event.currentTarget.select();
            setFocused(true);
          }}
          onChange={(event) => {
            if (event.target.value.trim() !== search || !open)
              setResult(undefined);
            setText(event.target.value);
            setActive(-1);
            setFocused(true);
            onChange(null);
          }}
          onKeyDown={(event) => {
            if (!open) return;
            if (event.key === "Escape") {
              event.preventDefault();
              setResult(undefined);
              setFocused(false);
              setActive(-1);
            }
            if (event.key === "Enter") {
              event.preventDefault();
              const choice = options[active];
              if (choice && !choice.reason) select(choice.member);
            }
            if (event.key === "ArrowDown" || event.key === "ArrowUp") {
              event.preventDefault();
              const step = event.key === "ArrowDown" ? 1 : -1;
              let next = active < 0 && step < 0 ? options.length : active;
              do {
                next += step;
              } while (options[next]?.reason);
              if (!options[next]) return;
              setActive(next);
              document
                .getElementById(id + "-" + next)
                ?.scrollIntoView({ block: "nearest" });
            }
          }}
        />
      </div>
      {selected && (
        <p className="mt-1 text-sm text-muted-foreground">
          {selected.id} · {selected.activeLoanCount} active{" "}
          {selected.activeLoanCount === 1 ? "loan" : "loans"}
        </p>
      )}
      {open && (
        <div className="mt-2 max-h-52 overflow-auto rounded-lg border text-sm">
          <ul id={id + "-list"} role="listbox" aria-label="Members">
            {options.map(({ member, reason }, index) => (
              <li
                key={member.id}
                id={id + "-" + index}
                role="option"
                aria-selected={index === active}
                aria-disabled={!!reason}
                className="flex cursor-pointer items-center justify-between gap-2 px-3 py-2 aria-disabled:cursor-not-allowed aria-disabled:text-muted-foreground aria-selected:bg-muted hover:bg-muted aria-disabled:hover:bg-transparent"
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => {
                  if (!reason) select(member);
                }}
              >
                <span className="wrap-anywhere">
                  <span className="block font-semibold">{member.name}</span>
                  <span className="text-xs text-muted-foreground">
                    {member.id}
                  </span>
                </span>
                <span
                  className={
                    reason
                      ? "text-xs font-medium text-destructive"
                      : "text-xs text-muted-foreground"
                  }
                >
                  {reason ??
                    `${member.activeLoanCount} / ${result?.loanLimit} loans`}
                </span>
              </li>
            ))}
          </ul>
          {(!options.length || result?.members.pageInfo.hasNextPage) && (
            <p role="status" className="p-3 text-muted-foreground">
              {result === undefined
                ? "Searching…"
                : !result
                  ? "Couldn’t search members. Try again."
                  : !options.length
                    ? "No matching members."
                    : "Showing the first 20 matches. Refine your search or enter a member ID."}
            </p>
          )}
        </div>
      )}
    </div>
  );
}
