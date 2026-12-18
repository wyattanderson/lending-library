import { ArrowDownLeft, ArrowUpRight } from "lucide-react";
import { useState } from "react";
import { graphql, useMutation } from "react-relay";
import type { RecordSourceSelectorProxy } from "relay-runtime";
import type { LoanActionsCheckoutMutation } from "./__generated__/LoanActionsCheckoutMutation.graphql";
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

type Equipment = { id: string; name: string; assetTag: string };
type Loan = { id: string; borrower: { name: string } };
type Props = { equipment: Equipment; loan?: Loan | null; after?: string };

function localDate(days: number) {
  const date = new Date();
  date.setDate(date.getDate() + days);
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, "0"),
    String(date.getDate()).padStart(2, "0"),
  ].join("-");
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
  const [open, setOpen] = useState(false);
  const [notice, setNotice] = useState("");
  const action = loan ? "Return item" : "New loan";
  return (
    <>
      {notice && (
        <p role="alert" className="mb-3 text-sm text-destructive">
          {notice}
        </p>
      )}
      {(loan || canCheckOut) && (
        <Button
          onClick={() => {
            setNotice("");
            setOpen(true);
          }}
          aria-haspopup="dialog"
        >
          {loan ? <ArrowDownLeft aria-hidden /> : <ArrowUpRight aria-hidden />}
          {action}
        </Button>
      )}
      {open && (
        <LoanDialog
          equipment={equipment}
          loan={loan}
          after={after}
          onClose={(message = "") => {
            setNotice(message);
            setOpen(false);
          }}
        />
      )}
    </>
  );
}

function LoanDialog({
  equipment,
  loan,
  after,
  onClose,
}: Props & { onClose: (message?: string) => void }) {
  const [checkout, checkingOut] =
    useMutation<LoanActionsCheckoutMutation>(checkoutMutation);
  const [returnItem, returning] =
    useMutation<LoanActionsReturnMutation>(returnMutation);
  const pending = checkingOut || returning;
  const [member, setMember] = useState<Borrower | null>(null);
  const [dueDate, setDueDate] = useState(() => localDate(7));
  const [maintenance, setMaintenance] = useState(false);
  const condition = maintenance ? "UNDER_MAINTENANCE" : "SERVICEABLE";
  const [error, setError] = useState("");
  const unknownError =
    "Couldn’t confirm the change. Refresh to check the loan.";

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
    const handlers = {
      // Relay merges the returned records immediately. Lists can gain rows
      // they didn't contain, so checking only the changed IDs misses pages.
      updater: (store: RecordSourceSelectorProxy) => {
        const payload = store.getRootField(
          loan ? "returnLoan" : "checkOutEquipment",
        );
        if (payload?.getType() !== "InvalidDueDateError")
          store.invalidateStore();
      },
      onError: () => setError(unknownError),
    };
    if (loan) {
      returnItem({
        ...handlers,
        variables: { loanId: loan.id, condition, after },
        onCompleted: (data) => complete(data.returnLoan),
      });
    } else if (member && dueDate) {
      checkout({
        ...handlers,
        variables: {
          input: {
            equipmentId: equipment.id,
            memberId: member.id,
            dueAt: new Date(dueDate + "T23:59:59.999").toISOString(),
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
          <h2 id="loan-title">{loan ? "Return item" : "New loan"}</h2>
          <p className="mt-1 wrap-anywhere text-sm text-muted-foreground">
            {equipment.name} · {equipment.assetTag}
          </p>
        </div>
        <fieldset disabled={pending} className="space-y-5 p-5 sm:p-6">
          {loan ? (
            <>
              <p className="wrap-anywhere">
                Confirm the return from <strong>{loan.borrower.name}</strong>.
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
              <MemberPicker
                selected={member}
                onChange={(value) => {
                  setMember(value);
                  setError("");
                }}
              />
              <label className="block text-sm font-semibold">
                Due date
                <input
                  type="date"
                  min={localDate(0)}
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
            <Button type="submit" disabled={!loan && (!member || !dueDate)}>
              {pending ? "Saving…" : loan ? "Confirm return" : "Open loan"}
            </Button>
          </div>
        </fieldset>
      </form>
    </dialog>
  );
}
