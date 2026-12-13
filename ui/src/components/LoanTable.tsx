import * as Dialog from "@radix-ui/react-dialog";
import { ChevronRight, X } from "lucide-react";
import { graphql, useFragment } from "react-relay";
import type { LoanTable_loan$key } from "./__generated__/LoanTable_loan.graphql";
import { Button } from "./ui/button";

const date = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "numeric",
  year: "numeric",
});

export function LoanTable({
  edges,
}: {
  edges: readonly { node: LoanTable_loan$key & { id: string } }[];
}) {
  if (!edges.length)
    return (
      <p className="border-t p-6 text-muted-foreground">No matching loans.</p>
    );
  return (
    <table className="data-table">
      <thead>
        <tr>
          <th>Equipment</th>
          <th className="hidden sm:table-cell">Borrower</th>
          <th>Due date</th>
          <th className="w-8">
            <span className="sr-only">Details</span>
          </th>
        </tr>
      </thead>
      <tbody>
        {edges.map(({ node }) => (
          <LoanRow key={node.id} loan={node} />
        ))}
      </tbody>
    </table>
  );
}

function LoanRow({ loan }: { loan: LoanTable_loan$key }) {
  const { equipment, borrower, checkedOutAt, dueAt, isOverdue, returnedAt } =
    useFragment(
      graphql`
        fragment LoanTable_loan on Loan {
          equipment {
            name
            assetTag
          }
          borrower {
            name
          }
          checkedOutAt
          dueAt
          isOverdue
          returnedAt
        }
      `,
      loan,
    );
  const due = date.format(new Date(dueAt));
  return (
    <tr className="relative hover:bg-muted/60">
      <td>
        <Dialog.Root>
          <Dialog.Trigger className="cursor-pointer text-left font-semibold after:absolute after:inset-0">
            {equipment.name}
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className="fixed inset-0 bg-black/35" />
            <Dialog.Content className="panel fixed top-1/2 left-1/2 w-[min(24rem,90vw)] -translate-1/2 p-6">
              <Dialog.Title className="text-xl font-semibold">
                {equipment.name}
              </Dialog.Title>
              <Dialog.Description className="text-muted-foreground">
                {equipment.assetTag} · Loan details
              </Dialog.Description>
              <dl className="mt-5 grid grid-cols-2 gap-3 border-t pt-5 text-sm">
                <dt>Borrower</dt>
                <dd>{borrower.name}</dd>
                <dt>Checked out</dt>
                <dd>{date.format(new Date(checkedOutAt))}</dd>
                <dt>Due date</dt>
                <dd>{due}</dd>
                <dt>Status</dt>
                <dd>
                  {returnedAt
                    ? "Returned " + date.format(new Date(returnedAt))
                    : isOverdue
                      ? "Overdue"
                      : "Active"}
                </dd>
              </dl>
              <Dialog.Close asChild>
                <Button
                  variant="ghost"
                  aria-label="Close"
                  className="absolute right-4 top-4"
                >
                  <X />
                </Button>
              </Dialog.Close>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <span className="block text-xs mt-1 text-muted-foreground">
          <span className="hidden sm:inline">{equipment.assetTag}</span>
          <span className="sm:hidden">{borrower.name}</span>
        </span>
      </td>
      <td className="hidden sm:table-cell">{borrower.name}</td>
      <td>
        <time
          dateTime={dueAt}
          className={
            isOverdue
              ? "rounded-md bg-[#fff0e9] px-2 py-1 text-xs font-semibold text-destructive whitespace-nowrap"
              : "text-xs"
          }
        >
          {due}
        </time>
        {returnedAt && (
          <span className="block text-xs text-muted-foreground">Returned</span>
        )}
      </td>
      <td>
        <ChevronRight aria-hidden className="size-4 text-muted-foreground" />
      </td>
    </tr>
  );
}
