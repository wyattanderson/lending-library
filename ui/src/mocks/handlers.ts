import { buildSchema, graphql, Kind, parse, visit } from "graphql";
import { http, HttpResponse } from "msw/http";
import schemaText from "../../../graph/schema.graphql?raw";

const schema = buildSchema(schemaText);
const names = [
  "Marcus Chen",
  "Elena Ruiz",
  "James Wilson",
  "Priya Shah",
  "Noah Bennett",
  "Sarah Kim",
  "Lucas Martin",
  "Amara Davis",
  "Theo Park",
  "Maya Patel",
  "Oliver Evans",
  "Nina Brooks",
];
const tools = [
  ["Cordless drill", "Power tools"],
  ["Circular saw", "Power tools"],
  ["Orbital sander", "Power tools"],
  ["Socket set", "Hand tools"],
  ["Step ladder", "Access"],
  ["Jigsaw", "Power tools"],
  ["Claw hammer", "Hand tools"],
  ["Angle grinder", "Power tools"],
  ["Tape measure", "Measuring"],
  ["Impact driver", "Power tools"],
  ["Bench vise", "Hand tools"],
  ["Bubble level", "Measuring"],
  ["Wood chisel", "Hand tools"],
  ["Pipe wrench", "Hand tools"],
  ["Table saw", "Power tools"],
  ["Heat gun", "Power tools"],
  ["Laser level", "Measuring"],
  ["Toolbox", "Storage"],
  ["Work light", "Lighting"],
];

function connection<T>(
  items: T[],
  { first, after }: { first: number; after?: string },
) {
  const start = Number(after ?? 0);
  const page = items.slice(start, start + first);
  return {
    totalCount: items.length,
    edges: page.map((node, i) => ({ node, cursor: String(start + i + 1) })),
    pageInfo: {
      hasNextPage: start + first < items.length,
      endCursor: String(start + page.length),
    },
  };
}

function workshop() {
  const loanLimit = 5;
  const now = Date.now();
  const minutesAgo = (minutes: number) =>
    new Date(now - minutes * 60000).toISOString();
  const day = 24 * 60;
  const members = names.map((name, i) => ({
    id: `member-${i}`,
    name,
    status: i === 11 ? "SUSPENDED" : "ACTIVE",
    activeLoanCount: 0,
  }));
  const equipment = tools.map(([name, category], i) => ({
    id: `equipment-${i}`,
    name,
    category: { name: category, id: `category-${category}` },
    assetTag: `EQ-${1042 + i * 3}`,
    condition: i === 14 ? "UNDER_MAINTENANCE" : "SERVICEABLE",
    availability: i === 14 ? "UNDER_MAINTENANCE" : "AVAILABLE",
  }));
  const categories = Array.from(
    new Map(equipment.map(({ category }) => [category.id, category])).values(),
  ).sort((a, b) => a.name.localeCompare(b.name));
  // Checkout age and due date, in days relative to the start of the demo.
  const loans = [1, 2, 3, 5, 7, -7, -4, -3, -2, -1].map((late, i) => {
    const returnedAt =
      i === 6 ? minutesAgo(28) : i === 9 ? minutesAgo(210) : null;
    if (!returnedAt) {
      members[i].activeLoanCount++;
      equipment[i].availability = "ON_LOAN";
    }
    return {
      __typename: "Loan",
      id: `loan-${i}`,
      equipment: equipment[i],
      borrower: members[i],
      checkedOutAt: minutesAgo(i === 5 ? 12 : i === 8 ? 135 : (7 + late) * day),
      dueAt: minutesAgo(late * day),
      returnedAt,
      isOverdue: late > 0,
      status: returnedAt ? "RETURNED" : "ACTIVE",
    };
  });
  // Give one member and one item enough older returns to page through history.
  const pastLoans = equipment.slice(7, 18).map((item, i) => {
    const age = (i + 1) * 21;
    return {
      __typename: "Loan",
      id: `past-loan-${i}`,
      equipment: item,
      borrower: members[0],
      checkedOutAt: minutesAgo(age * day),
      dueAt: minutesAgo((age - 7) * day),
      returnedAt: minutesAgo((age - 4) * day),
      isOverdue: false,
      status: "RETURNED",
    };
  });
  loans.push(...pastLoans);
  loans.push(
    ...pastLoans.slice(0, 10).map((loan, i) => ({
      ...loan,
      id: `sander-loan-${i}`,
      equipment: equipment[2],
      borrower: members[i + 1],
    })),
  );
  loans.sort((a, b) => b.checkedOutAt.localeCompare(a.checkedOutAt));
  const events = [
    [5, "CHECKED_OUT", 12],
    [6, "RETURNED", 28],
    [7, "EXTENDED", 62],
    [8, "CHECKED_OUT", 135],
    [9, "RETURNED", 210],
  ] as const;
  const activity = events.map(([i, kind, minutes]) => {
    const loan = loans.find((loan) => loan.id === `loan-${i}`)!;
    return {
      id: `event-${i}`,
      kind,
      occurredAt: minutesAgo(minutes),
      dueAt: loan.dueAt,
      loan,
    };
  });
  const member = ({ id }: { id: string }) => {
    const member = members.find((item) => item.id === id);
    if (!member) return null;
    const history = loans.filter((loan) => loan.borrower.id === id);
    return {
      __typename: "Member",
      ...member,
      activeLoans: (args: { first: number }) =>
        connection(
          history.filter((loan) => !loan.returnedAt),
          args,
        ),
      loanHistory: (args: { first: number }) => connection(history, args),
    };
  };
  const equipmentItem = ({ id }: { id: string }) => {
    const item = equipment.find((item) => item.id === id);
    if (!item) return null;
    const history = loans.filter((loan) => loan.equipment.id === id);
    return {
      __typename: "Equipment",
      ...item,
      currentLoan: history.find((loan) => !loan.returnedAt),
      loanHistory: (args: { first: number }) => connection(history, args),
    };
  };
  type Loan = (typeof loans)[number];
  function loanRecord(loan: Loan) {
    return { ...loan, equipment: equipmentItem(loan.equipment) };
  }
  function change(loan: Loan, kind: "CHECKED_OUT" | "RETURNED" | "EXTENDED") {
    activity.unshift({
      id: `activity-${activity.length}`,
      kind,
      occurredAt: new Date().toISOString(),
      dueAt: loan.dueAt,
      loan,
    });
    return { __typename: "LoanChange", loan: loanRecord(loan) };
  }
  const missing = (requestedId: string) => ({
    __typename: "NotFoundError",
    message: "Record not found.",
    requestedId,
  });
  const alreadyReturned = (loan: Loan) => ({
    __typename: "LoanAlreadyReturnedError",
    message: "This loan was already returned.",
    loan: loanRecord(loan),
  });
  return {
    loanLimit,
    checkOutEquipment: ({
      input,
    }: {
      input: { equipmentId: string; memberId: string; dueAt: string };
    }) => {
      const item = equipment.find((item) => item.id === input.equipmentId);
      const borrower = members.find((member) => member.id === input.memberId);
      if (!item) return missing(input.equipmentId);
      if (!borrower) return missing(input.memberId);
      if (item.availability !== "AVAILABLE")
        return item.availability === "ON_LOAN"
          ? {
              __typename: "EquipmentOnLoanError",
              message: "Equipment already on loan.",
              equipment: equipmentItem(item),
            }
          : {
              __typename: "EquipmentUnderMaintenanceError",
              message: "Equipment under maintenance.",
              equipment: equipmentItem(item),
            };
      if (borrower.status === "SUSPENDED")
        return {
          __typename: "MemberSuspendedError",
          message: "Member suspended.",
          member: borrower,
        };
      if (borrower.activeLoanCount >= loanLimit)
        return {
          __typename: "LoanLimitReachedError",
          message: "Loan limit reached.",
          member: borrower,
          limit: loanLimit,
        };
      if (Date.parse(input.dueAt) <= Date.now())
        return {
          __typename: "InvalidDueDateError",
          message: "Choose a future due date.",
        };
      const loan = {
        __typename: "Loan",
        id: `loan-${loans.length}`,
        equipment: item,
        borrower,
        checkedOutAt: new Date().toISOString(),
        dueAt: input.dueAt,
        returnedAt: null,
        isOverdue: false,
        status: "ACTIVE",
      };
      loans.unshift(loan);
      item.availability = "ON_LOAN";
      borrower.activeLoanCount++;
      return change(loan, "CHECKED_OUT");
    },
    extendLoan: ({ input }: { input: { loanId: string; dueAt: string } }) => {
      const loan = loans.find((entry) => entry.id === input.loanId);
      if (!loan) return missing(input.loanId);
      if (loan.returnedAt) return alreadyReturned(loan);
      if (
        !(
          Date.parse(input.dueAt) > Math.max(Date.now(), Date.parse(loan.dueAt))
        )
      )
        return {
          __typename: "InvalidDueDateError",
          message: "Choose a future date later than the current due date.",
        };
      loan.dueAt = input.dueAt;
      loan.isOverdue = false;
      return change(loan, "EXTENDED");
    },
    returnLoan: ({
      loanId,
      condition,
    }: {
      loanId: string;
      condition?: string;
    }) => {
      const loan = loans.find((entry) => entry.id === loanId);
      if (!loan) return missing(loanId);
      if (loan.returnedAt) return alreadyReturned(loan);
      loan.returnedAt = new Date().toISOString();
      loan.status = "RETURNED";
      loan.isOverdue = false;
      loan.borrower.activeLoanCount--;
      const item = loan.equipment;
      item.condition = condition ?? item.condition;
      item.availability =
        item.condition === "SERVICEABLE" ? "AVAILABLE" : "UNDER_MAINTENANCE";
      return change(loan, "RETURNED");
    },
    node: (args: { id: string }) =>
      member(args) ??
      equipmentItem(args) ??
      loans.find((loan) => loan.id === args.id),
    overview: {
      id: "workshop",
      equipmentCount: equipment.length,
      availableEquipmentCount: () =>
        equipment.filter((item) => item.availability === "AVAILABLE").length,
      equipmentUnderMaintenanceCount: () =>
        equipment.filter((item) => item.availability === "UNDER_MAINTENANCE")
          .length,
      loanCount: () => loans.length,
      activeLoanCount: () => loans.filter((loan) => !loan.returnedAt).length,
      overdueLoanCount: () => loans.filter((loan) => loan.isOverdue).length,
      memberCount: members.length,
      recentActivity: ({ limit }: { limit: number }) =>
        activity.slice(0, limit),
    },
    loans: (args: { filter: string; first: number }) =>
      connection(
        loans.filter(
          (loan) =>
            args.filter === "ALL" ||
            args.filter === loan.status ||
            (args.filter === "OVERDUE" && loan.isOverdue),
        ),
        args,
      ),
    member,
    members: (args: { first: number; search?: string }) =>
      connection(
        members
          .filter(({ id, name }) => {
            const search = args.search?.trim().toLowerCase() ?? "";
            return id === search || name.toLowerCase().includes(search);
          })
          .sort((a, b) => a.name.localeCompare(b.name)),
        args,
      ),
    equipmentItem,
    categories,
    equipment: (args: {
      first: number;
      search?: string;
      categoryId?: string;
      availability?: string;
    }) => {
      const query = args.search?.trim().toLowerCase() ?? "";
      return connection(
        equipment
          .filter(
            (item) =>
              (!args.categoryId || args.categoryId === item.category.id) &&
              (!args.availability || args.availability === item.availability) &&
              (item.name.toLowerCase().includes(query) ||
                item.assetTag.toLowerCase().includes(query)),
          )
          .sort(
            (a, b) => a.name.localeCompare(b.name) || a.id.localeCompare(b.id),
          )
          .map(equipmentItem),
        args,
      );
    },
  };
}

const rootValue = workshop();

// GraphQL.js 16 executes deferred fields inline. Reproduce gqlgen's multipart
// response so the demo and UI tests exercise the same Relay network layer.
export async function workshopResponse(
  request: Request,
  waitForField?: (field: string) => Promise<void>,
) {
  const { query, variables } = (await request.json()) as {
    query: string;
    variables: Record<string, unknown>;
  };
  const result = await graphql({
    schema,
    source: query,
    variableValues: variables,
    rootValue,
  });
  const node = result.data?.node as Record<string, unknown> | undefined;
  if (!node || !request.headers.get("Accept")?.includes("multipart/mixed"))
    return HttpResponse.json(result);

  // Each deferred spread on node selects a loan field plus the node ID.
  const labels = new Map<string, string>();
  const document = parse(query);
  visit(document, {
    FragmentSpread(spread) {
      const defer = spread.directives?.find((d) => d.name.value === "defer");
      const label = defer?.arguments?.find(
        (a) => a.name.value === "label",
      )?.value;
      if (label?.kind === Kind.STRING)
        labels.set(spread.name.value, label.value);
    },
  });
  const patches: { label: string; field: string; value: unknown }[] = [];
  for (const fragment of document.definitions) {
    if (fragment.kind !== Kind.FRAGMENT_DEFINITION) continue;
    const label = labels.get(fragment.name.value);
    if (!label) continue;
    for (const selection of fragment.selectionSet.selections) {
      if (selection.kind !== Kind.FIELD) continue;
      const field = selection.name.value;
      if (field === "id" || !(field in node)) continue;
      patches.push({ label, field, value: node[field] });
      node[field] = null;
    }
  }
  if (!patches.length) return HttpResponse.json(result);

  const stream = new ReadableStream({
    async start(controller) {
      const encoder = new TextEncoder();
      const send = (data: object, hasNext: boolean) => {
        controller.enqueue(
          encoder.encode(
            `Content-Type: application/json\r\n\r\n${JSON.stringify({ ...data, hasNext })}\r\n---${hasNext ? "" : "--"}\r\n`,
          ),
        );
      };
      controller.enqueue(encoder.encode("---\r\n"));
      send(result, true);
      const responses = patches.map(({ label, field, value }) => ({
        label,
        path: ["node"],
        data: { [field]: value },
      }));
      if (waitForField) {
        let remaining = patches.length;
        await Promise.all(
          responses.map(async (patch, i) => {
            const { field } = patches[i];
            try {
              await waitForField(field);
              send({ incremental: [patch] }, --remaining > 0);
            } catch {
              const errors = [
                { message: "Unavailable", path: ["node", field] },
              ];
              send(
                {
                  incremental: [{ ...patch, data: { [field]: null }, errors }],
                },
                --remaining > 0,
              );
            }
          }),
        );
      } else {
        send({ incremental: responses }, false);
      }
      controller.close();
    },
  });
  return new HttpResponse(stream, {
    headers: {
      "Content-Type": 'multipart/mixed;boundary="-";deferSpec=20220824',
    },
  });
}

export const handlers = [
  http.post("*/graphql", ({ request }) => workshopResponse(request)),
];
