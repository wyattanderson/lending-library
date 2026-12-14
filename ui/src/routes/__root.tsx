import { createRootRoute, Link, Outlet } from "@tanstack/react-router";
import { ArrowLeftRight, LayoutDashboard, Users, Wrench } from "lucide-react";
import { Suspense } from "react";
import { Button } from "@/components/ui/button";
import mark from "@/mark.svg";

export const Route = createRootRoute({
  component: Layout,
  notFoundComponent: () => (
    <Link to="/">Page not found. Return to overview</Link>
  ),
});

const navigation = [
  ["/", "Overview", LayoutDashboard],
  ["/equipment", "Equipment", Wrench],
  ["/members", "Members", Users],
  ["/loans", "Loans", ArrowLeftRight],
] as const;

function Layout() {
  return (
    <>
      <header className="bg-[#123d34] text-white">
        <div className="wrap flex flex-wrap items-center justify-between gap-x-6 min-h-18">
          <Link
            to="/"
            className="flex items-center gap-2.5 py-4 text-xl font-bold tracking-tight"
          >
            <img src={mark} alt="" className="size-9" />
            Lending Library
          </Link>
          <nav
            className="order-last flex justify-between w-full gap-1 md:gap-6 lg:gap-8 lg:order-none lg:w-auto lg:mr-auto lg:ml-8"
            aria-label="Main"
          >
            {navigation.map(([to, label, Icon]) => (
              <Link
                key={to}
                to={to}
                activeOptions={{ exact: to === "/", includeSearch: false }}
                className="flex items-center gap-2 border-b-[3px] border-transparent pt-1 h-12 lg:h-18 text-sm font-medium text-white/75 hover:text-white aria-[current=page]:text-white aria-[current=page]:border-[#ffc759]"
              >
                <Icon className="hidden sm:block size-[17px]" />
                {label}
              </Link>
            ))}
          </nav>
          {import.meta.env.MODE === "demo" && (
            <span className="flex items-center gap-2 rounded-full border border-white/20 bg-white/5 px-3 py-1.5 text-xs font-medium">
              <span className="size-2 rounded-full bg-[#ffc759]" />
              Demo data
            </span>
          )}
        </div>
      </header>
      <main className="wrap py-7 sm:py-10">
        <Suspense fallback={<p role="status">Loading workshop…</p>}>
          <Outlet />
        </Suspense>
      </main>
    </>
  );
}

export function LoadError() {
  return (
    <div role="alert" className="panel p-8 text-center">
      <h2>Couldn’t load workshop data</h2>
      <p className="mt-2 mb-5 text-muted-foreground">
        Check that the GraphQL service is running and try again.
      </p>
      <Button onClick={() => window.location.reload()}>Try again</Button>
    </div>
  );
}
