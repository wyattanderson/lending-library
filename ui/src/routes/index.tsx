import { createFileRoute, Link } from "@tanstack/react-router";
import {
  ArrowDownLeft,
  ArrowRight,
  ArrowUpRight,
  CalendarDays,
  CircleCheck,
  Clock3,
  History,
  Wrench,
} from "lucide-react";
import { graphql, useLazyLoadQuery } from "react-relay";
import { LoanTable } from "@/components/LoanTable";
import { Button } from "@/components/ui/button";
import { loanDate } from "@/lib/loans";
import type { indexQuery } from "./__generated__/indexQuery.graphql";
import tools from "@/art/tools.svg";
import clipboard from "@/art/clipboard.svg";
import clock from "@/art/clock.svg";
import members from "@/art/members.svg";

export const Route = createFileRoute("/")({ component: Overview });

const actions = {
  CHECKED_OUT: {
    icon: ArrowUpRight,
    text: "checked out",
    color: "bg-[#faedc9] text-[#84580b]",
  },
  RETURNED: {
    icon: ArrowDownLeft,
    text: "returned",
    color: "bg-[#dcf1e6] text-primary",
  },
  EXTENDED: {
    icon: Clock3,
    text: "extended the loan for",
    color: "bg-[#e5eefb] text-[#325885]",
  },
  "%future added value": { icon: Clock3, text: "updated", color: "bg-muted" },
};

function Overview() {
  const { overview, loans } = useLazyLoadQuery<indexQuery>(
    graphql`
      query indexQuery {
        overview {
          equipmentCount
          availableEquipmentCount
          equipmentUnderMaintenanceCount
          loanCount
          activeLoanCount
          overdueLoanCount
          memberCount
          recentActivity(limit: 5) {
            id
            kind
            occurredAt
            dueAt
            loan {
              id
              ...LoanTable_loan
              borrower {
                name
              }
              equipment {
                name
              }
            }
          }
        }
        loans(filter: OVERDUE, first: 5) {
          edges {
            node {
              id
              ...LoanTable_loan
            }
          }
        }
      }
    `,
    {},
  );
  const metrics = [
    ["Equipment", overview.equipmentCount, tools, "/equipment", {}],
    [
      "Active loans",
      overview.activeLoanCount,
      clipboard,
      "/loans",
      { filter: "ACTIVE" },
    ],
    [
      "Overdue",
      overview.overdueLoanCount,
      clock,
      "/loans",
      { filter: "OVERDUE" },
    ],
    ["Members", overview.memberCount, members, "/members", {}],
  ] as const;

  return (
    <>
      <div className="page-heading">
        <h1>Workshop overview</h1>
        <span className="flex items-center gap-2 text-sm font-medium text-muted-foreground">
          <CalendarDays className="size-4" />
          {new Date().toLocaleDateString("en-US", { dateStyle: "full" })}
        </span>
      </div>
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3 sm:gap-5">
        {metrics.map(([title, value, image, to, search]) => (
          <Link
            key={title}
            aria-label={`${title} ${value}`}
            to={to}
            search={search}
            className="panel flex items-center justify-between px-4 py-5 sm:p-6 transition-colors hover:border-primary/60"
          >
            <div>
              <span className="block text-xs sm:text-sm font-medium text-muted-foreground">
                {title}
              </span>
              <span className="block text-3xl sm:text-[2.5rem] leading-tight tracking-tight font-semibold mt-2">
                {value.toLocaleString("en-US")}
              </span>
            </div>
            <img src={image} alt="" className="w-[40%] max-w-24" />
          </Link>
        ))}
      </div>
      <nav
        aria-label="Workshop totals"
        className="my-5 flex flex-wrap gap-x-6 gap-y-3 text-sm font-medium text-primary"
      >
        <Link
          to="/equipment"
          search={{ availability: "AVAILABLE" }}
          className="flex items-center gap-2 hover:underline"
        >
          <CircleCheck aria-hidden className="size-4" />
          {overview.availableEquipmentCount.toLocaleString("en-US")} available
        </Link>
        <Link
          to="/equipment"
          search={{ availability: "UNDER_MAINTENANCE" }}
          className="flex items-center gap-2 hover:underline"
        >
          <Wrench aria-hidden className="size-4" />
          {overview.equipmentUnderMaintenanceCount.toLocaleString("en-US")}{" "}
          under maintenance
        </Link>
        <Link to="/loans" className="flex items-center gap-2 hover:underline">
          <History aria-hidden className="size-4" />
          {overview.loanCount.toLocaleString("en-US")} total{" "}
          {overview.loanCount === 1 ? "loan" : "loans"}
        </Link>
      </nav>
      <div className="grid lg:grid-cols-[1.7fr_1fr] gap-6 items-start">
        <section aria-labelledby="overdue-heading" className="panel">
          <div className="flex items-center justify-between p-4 sm:px-6 sm:py-5">
            <h2 id="overdue-heading">Overdue loans</h2>
            <Button variant="ghost" asChild className="-mr-2">
              <Link to="/loans" search={{ filter: "OVERDUE" }}>
                View all <ArrowRight />
              </Link>
            </Button>
          </div>
          <LoanTable edges={loans.edges} view="overview" />
        </section>
        <section
          aria-labelledby="activity-heading"
          className="panel p-5 sm:p-6"
        >
          <h2 id="activity-heading">Recent activity</h2>
          <ol className="mt-6">
            {overview.recentActivity.map(
              ({ id, kind, occurredAt, dueAt, loan }) => {
                const {
                  icon: Icon,
                  text,
                  color,
                } = actions[kind] ?? actions["%future added value"];
                return (
                  <li
                    key={id}
                    className="flex relative gap-3 pb-6 last:pb-0 before:absolute before:top-9 before:bottom-0 before:left-[17px] before:border-l before:border-border last:before:hidden"
                  >
                    <span
                      className={`grid size-9 shrink-0 place-items-center rounded-full ${color}`}
                    >
                      <Icon className="size-[18px]" />
                    </span>
                    <Link
                      to="/loans/$loanId"
                      params={{ loanId: loan.id }}
                      search={{ from: "overview" }}
                      className="text-sm leading-5 wrap-anywhere hover:text-primary hover:underline"
                    >
                      <strong className="font-semibold">
                        {loan.borrower.name}
                      </strong>{" "}
                      {text}{" "}
                      <strong className="font-semibold">
                        {loan.equipment.name}
                      </strong>
                      {kind === "EXTENDED" && (
                        <>
                          {" "}
                          until{" "}
                          <time dateTime={dueAt}>
                            {loanDate.format(new Date(dueAt))}
                          </time>
                        </>
                      )}
                      <time
                        dateTime={occurredAt}
                        className="block text-xs text-muted-foreground mt-1.5"
                      >
                        {new Date(occurredAt).toLocaleString("en-US", {
                          month: "short",
                          day: "numeric",
                          hour: "numeric",
                          minute: "2-digit",
                        })}
                      </time>
                    </Link>
                  </li>
                );
              },
            )}
          </ol>
          {!overview.recentActivity.length && (
            <p className="text-muted-foreground">No recent activity.</p>
          )}
        </section>
      </div>
    </>
  );
}
