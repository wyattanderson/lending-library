import { ArrowDownLeft, ArrowUpRight, CalendarPlus } from "lucide-react";
import { useState } from "react";
import { graphql, useMutation } from "react-relay";
import type { RecordSourceSelectorProxy } from "relay-runtime";
import { loanDate } from "@/lib/loans";
import type { LoanActionsCheckoutMutation } from "./__generated__/LoanActionsCheckoutMutation.graphql";
import type { LoanActionsExtendMutation } from "./__generated__/LoanActionsExtendMutation.graphql";
import type { LoanActionsReturnMutation } from "./__generated__/LoanActionsReturnMutation.graphql";
import { MemberPicker, type Borrower } from "./MemberPicker";
import { Button } from "./ui/button";

// Refresh the displayed history page and current loan together with the write.
void graphql`
  fragment LoanActions_equipment on Equipment {
    condition
    availability
    ...equipment_current
    ...equipment_history
  }
`;

void graphql`
  fragment LoanActions_loan on Loan {
    ...LoanTable_loan
    equipment {
      ...LoanActions_equipment
    }
    borrower {
      status
      activeLoanCount
    }
  }
`;

const checkoutMutation = graphql`
  mutation LoanActionsCheckoutMutation(
    $input: CheckOutEquipmentInput!
    $after: String
  ) {
    checkOutEquipment(input: $input) {
      __typename
      ... on LoanChange {
        loan {
          ...LoanActions_loan
        }
      }
      ... on UserError @alias(as: "error") {
        message
      }
      ... on EquipmentOnLoanError {
        equipment {
          ...LoanActions_equipment
        }
      }
      ... on EquipmentUnderMaintenanceError {
        equipment {
          ...LoanActions_equipment
        }
      }
      ... on MemberSuspendedError {
        member {
          status
          activeLoanCount
        }
      }
      ... on LoanLimitReachedError {
        member {
          status
          activeLoanCount
        }
      }
      ... on NotFoundError {
        requestedId
      }
    }
  }
`;

const returnMutation = graphql`
  mutation LoanActionsReturnMutation(
    $loanId: ID!
    $condition: EquipmentCondition!
    $after: String
  ) {
    returnLoan(loanId: $loanId, condition: $condition) {
      __typename
      ... on LoanChange {
        loan {
          ...LoanActions_loan
        }
      }
      ... on UserError @alias(as: "error") {
        message
      }
      ... on LoanAlreadyReturnedError {
        loan {
          ...LoanActions_loan
        }
      }
    }
  }
`;

const extendMutation = graphql`
  mutation LoanActionsExtendMutation($input: ExtendLoanInput!, $after: String)
  @raw_response_type {
    extendLoan(input: $input) {
      __typename
      ... on LoanChange {
        loan {
          id
          dueAt
          isOverdue
        }
      }
      ... on InvalidDueDateError {
        message
      }
      ... on NotFoundError {
        message
      }
      ... on LoanAlreadyReturnedError {
        message
        loan {
          ...LoanActions_loan
        }
      }
    }
  }
`;

const unknownError = "Couldn’t confirm the change. Refresh to check the loan.";

type Equipment = { id: string; name: string; assetTag: string };
type Loan = { id: string; dueAt: string; borrower: { name: string } };
type Props = { equipment: Equipment; loan?: Loan | null; after?: string };

type Action = { kind: "checkout" } | { kind: "return" | "extend"; loan: Loan };

const actions = {
  checkout: { title: "New loan", submit: "Open loan" },
  return: { title: "Return item", submit: "Confirm return" },
  extend: { title: "Extend loan", submit: "Save extension" },
};

function localDate(days: number, from = Date.now()) {
  const date = new Date(from);
  date.setDate(date.getDate() + days);
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, "0"),
    String(date.getDate()).padStart(2, "0"),
  ].join("-");
}

function endOfDay(date: string) {
  return new Date(date + "T23:59:59.999").toISOString();
}

function showDialog(dialog: HTMLDialogElement) {
  dialog.showModal();
  return () => dialog.close();
}

export function LoanActions({
  equipment,
  loan,
  after,
  canCheckOut,
}: Props & { canCheckOut?: boolean }) {
  const [action, setAction] = useState<Action>();
  const [notice, setNotice] = useState("");
  const [extend, extending] =
    useMutation<LoanActionsExtendMutation>(extendMutation);

  function open(next: Action) {
    setNotice("");
    setAction(next);
  }

  function extendLoan(loanId: string, dueAt: string) {
    setAction(undefined);
    extend({
      variables: { input: { loanId, dueAt }, after },
      optimisticResponse: {
        extendLoan: {
          __typename: "LoanChange",
          loan: { id: loanId, dueAt, isOverdue: false },
        },
      },
      // The overdue lists and overview can change even if another desk
      // extended or returned this loan first.
      updater: (store) => store.invalidateStore(),
      onCompleted: ({ extendLoan: result }) => {
        if (result?.__typename !== "LoanChange")
          setNotice(
            result && "message" in result ? result.message : unknownError,
          );
      },
      onError: () => setNotice(unknownError),
    });
  }

  if (!loan && !canCheckOut && !notice && !action) return null;

  return (
    <div className="flex flex-wrap items-center gap-2">
      {notice && (
        <p role="alert" className="w-full text-sm text-destructive">
          {notice}
        </p>
      )}
      {loan && (
        <Button
          variant="outline"
          disabled={extending}
          onClick={() => open({ kind: "extend", loan })}
          aria-haspopup="dialog"
        >
          <CalendarPlus aria-hidden />
          {extending ? "Extending…" : actions.extend.title}
        </Button>
      )}
      {(loan || canCheckOut) && (
        <Button
          disabled={extending}
          onClick={() =>
            open(loan ? { kind: "return", loan } : { kind: "checkout" })
          }
          aria-haspopup="dialog"
        >
          {loan ? <ArrowDownLeft aria-hidden /> : <ArrowUpRight aria-hidden />}
          {loan ? actions.return.title : actions.checkout.title}
        </Button>
      )}
      {action && (
        <LoanDialog
          equipment={equipment}
          action={action}
          after={after}
          onExtend={extendLoan}
          onClose={(message = "") => {
            setNotice(message);
            setAction(undefined);
          }}
        />
      )}
    </div>
  );
}

function LoanDialog({
  equipment,
  action,
  after,
  onExtend,
  onClose,
}: {
  equipment: Equipment;
  action: Action;
  after?: string;
  onExtend: (loanId: string, dueAt: string) => void;
  onClose: (message?: string) => void;
}) {
  const [checkout, checkingOut] =
    useMutation<LoanActionsCheckoutMutation>(checkoutMutation);
  const [returnItem, returning] =
    useMutation<LoanActionsReturnMutation>(returnMutation);
  const pending = checkingOut || returning;
  const [member, setMember] = useState<Borrower | null>(null);
  const currentDue =
    action.kind === "extend" ? Date.parse(action.loan.dueAt) : undefined;
  const [dueDate, setDueDate] = useState(() =>
    localDate(7, Math.max(Date.now(), currentDue ?? 0)),
  );
  const today = localDate(0);
  const minimum =
    currentDue !== undefined && localDate(0, currentDue) >= today
      ? localDate(1, currentDue)
      : today;
  const [maintenance, setMaintenance] = useState(false);
  const condition = maintenance ? "UNDER_MAINTENANCE" : "SERVICEABLE";
  const [error, setError] = useState("");

  function complete(
    result:
      | LoanActionsCheckoutMutation["response"]["checkOutEquipment"]
      | LoanActionsReturnMutation["response"]["returnLoan"],
  ) {
    switch (result?.__typename) {
      case "LoanChange":
        return onClose();
      case "EquipmentOnLoanError":
        return onClose("Another checkout was recorded for this item.");
      case "EquipmentUnderMaintenanceError":
        return onClose("This item is now under maintenance.");
      case "LoanAlreadyReturnedError":
        return onClose("This loan was already returned.");
      case "MemberSuspendedError":
      case "LoanLimitReachedError":
        setMember(null);
        break;
      case "NotFoundError":
        if ("requestedId" in result && result.requestedId === member?.id)
          setMember(null);
        else return onClose(result.error?.message ?? unknownError);
    }
    setError(result?.error?.message ?? unknownError);
  }

  function submit() {
    if (pending) return;
    setError("");
    if (action.kind === "extend") {
      onExtend(action.loan.id, endOfDay(dueDate));
      return;
    }
    const handlers = {
      // Relay merges the returned records immediately. Lists can gain rows
      // they didn't contain, so checking only the changed IDs misses pages.
      updater: (store: RecordSourceSelectorProxy) => {
        const payload = store.getRootField(
          action.kind === "return" ? "returnLoan" : "checkOutEquipment",
        );
        if (payload?.getType() !== "InvalidDueDateError")
          store.invalidateStore();
      },
      onError: () => setError(unknownError),
    };
    if (action.kind === "return") {
      returnItem({
        ...handlers,
        variables: { loanId: action.loan.id, condition, after },
        onCompleted: (data) => complete(data.returnLoan),
      });
    } else if (member && dueDate) {
      checkout({
        ...handlers,
        variables: {
          input: {
            equipmentId: equipment.id,
            memberId: member.id,
            dueAt: endOfDay(dueDate),
          },
          after,
        },
        onCompleted: (data) => complete(data.checkOutEquipment),
      });
    }
  }

  return (
    <dialog
      ref={showDialog}
      aria-labelledby="loan-title"
      className="panel m-auto w-[calc(100%-2rem)] max-w-md text-foreground shadow-xl backdrop:bg-[#102f29]/50"
      onCancel={(event) => {
        event.preventDefault();
        if (!pending) onClose();
      }}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <div className="border-b p-5 sm:p-6">
          <h2 id="loan-title">{actions[action.kind].title}</h2>
          <p className="mt-1 wrap-anywhere text-sm text-muted-foreground">
            {equipment.name} · {equipment.assetTag}
          </p>
        </div>
        <fieldset disabled={pending} className="space-y-5 p-5 sm:p-6">
          {action.kind === "return" ? (
            <>
              <p className="wrap-anywhere">
                Confirm the return from{" "}
                <strong>{action.loan.borrower.name}</strong>.
              </p>
              <label className="block text-sm font-semibold">
                Equipment condition
                <select
                  value={condition}
                  onChange={(event) =>
                    setMaintenance(event.target.value === "UNDER_MAINTENANCE")
                  }
                  className="mt-2 block w-full rounded-lg border bg-card px-3 py-2 text-base font-normal"
                >
                  <option value="SERVICEABLE">Serviceable</option>
                  <option value="UNDER_MAINTENANCE">Under maintenance</option>
                </select>
              </label>
              <p className="text-sm text-muted-foreground">
                {!maintenance
                  ? "The item will be available for a new loan."
                  : "The item can’t be borrowed while under maintenance."}
              </p>
            </>
          ) : (
            <>
              {action.kind === "extend" ? (
                <p className="wrap-anywhere">
                  Borrowed by <strong>{action.loan.borrower.name}</strong>.
                  Current due date is{" "}
                  {loanDate.format(new Date(action.loan.dueAt))}.
                </p>
              ) : (
                <MemberPicker
                  selected={member}
                  onChange={(value) => {
                    setMember(value);
                    setError("");
                  }}
                />
              )}
              <label className="block text-sm font-semibold">
                {action.kind === "extend" ? "New due date" : "Due date"}
                <input
                  type="date"
                  min={minimum}
                  required
                  value={dueDate}
                  onChange={(event) => {
                    setDueDate(event.target.value);
                    setError("");
                  }}
                  className="mt-2 block w-full rounded-lg border px-3 py-2 text-base font-normal"
                />
              </label>
            </>
          )}
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <div className="flex justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => onClose()}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={
                (action.kind === "checkout" && !member) ||
                (action.kind !== "return" && !dueDate)
              }
            >
              {pending ? "Saving…" : actions[action.kind].submit}
            </Button>
          </div>
        </fieldset>
      </form>
    </dialog>
  );
}
