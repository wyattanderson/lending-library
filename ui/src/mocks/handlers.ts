import { buildSchema, graphql } from "graphql";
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
  // Checkout age and due date, in days relative to the start of the demo.
  const loans = [1, 2, 3, 5, 7, -7, -4, -3, -2, -1].map((late, i) => {
    const returnedAt =
      i === 6 ? minutesAgo(28) : i === 9 ? minutesAgo(210) : null;
    if (!returnedAt) {
      members[i].activeLoanCount++;
      equipment[i].availability = "ON_LOAN";
    }
    return {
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
  const activity = [
    [5, "CHECKED_OUT", 12],
    [6, "RETURNED", 28],
    [7, "EXTENDED", 62],
    [8, "CHECKED_OUT", 135],
    [9, "RETURNED", 210],
  ] as const;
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
  return {
    node: (args: { id: string }) => member(args) ?? equipmentItem(args),
    overview: {
      id: "workshop",
      equipmentCount: equipment.length,
      activeLoanCount: loans.filter((loan) => !loan.returnedAt).length,
      overdueLoanCount: loans.filter((loan) => loan.isOverdue).length,
      memberCount: members.length,
      recentActivity: activity.map(([i, kind, minutes]) => ({
        id: `event-${i}`,
        kind,
        occurredAt: minutesAgo(minutes),
        loan: loans.find((loan) => loan.id === `loan-${i}`),
      })),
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
    members: (args: { first: number }) =>
      connection(
        members.sort((a, b) => a.name.localeCompare(b.name)),
        args,
      ),
    equipmentItem,
    equipment: (args: { first: number; search?: string }) =>
      connection(
        equipment
          .filter((item) =>
            `${item.name} ${item.assetTag}`
              .toLowerCase()
              .includes(args.search?.toLowerCase() ?? ""),
          )
          .sort((a, b) => a.name.localeCompare(b.name)),
        args,
      ),
  };
}

const rootValue = workshop();
export const handlers = [
  http.post("*/graphql", async ({ request }) => {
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
    return HttpResponse.json(result);
  }),
];
