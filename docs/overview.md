# Equipment lending library

A fictional community workshop lends tools to its members. You run the lending
desk as an administrator, with no sign-in or user accounts. The same loan shows
up in several places, so a routine checkout or return gives us a way to explore
how a React and Relay client and a Go GraphQL service work together.

## What the workshop tracks

Each **equipment** record represents one physical item in a **category**. Two
identical drills can be on loan to different **members**. A **loan** connects
one item to one member and records when it's due.

- An item can have only one active loan. You can't mark it for maintenance
  while it's on loan or lend it out while it's under maintenance.
- A member can have up to five active loans. Suspended members can't borrow.
- You can extend a loan's due date or record a return. A loan that's past due
  stays active until returned. Returned loans remain in the borrowing history.

## App sketch

| View | What you can see and do |
| --- | --- |
| Overview | Check workshop totals, overdue loans, and recent lending activity. |
| Equipment | Search and filter a paginated list showing each item's category, availability, and current borrower. Open an item for its current loan and paginated history. |
| Members | Page through the directory with active loan counts. Open a member to see membership status, active loans, and borrowing history. |
| Loans | Browse all loans or filter by active, returned, or overdue. Check out an item, record a return, or extend a due date. |

## Scenarios to try

### Return an overdue drill

Return the drill from the loans view, then open the item and the member. The
drill is available again and has no current borrower. The member has one fewer
active loan. The loan leaves the active and overdue lists but stays in both
histories. The overview counts and recent activity reflect the return.

### Race two checkouts

Open the same available drill in two browser sessions. Try to lend it to
different members. One checkout succeeds. The other session explains that the
drill is already on loan, rolls back any optimistic changes, and shows the
actual borrower.

### Load part of a member's record

Delay the member's active loans and make the history request fail. The name and
membership status appear immediately, followed by the active loans. You can
retry just the history while the rest of the page stays usable.

### Change a list between pages

Load several pages of available equipment. Check out an item in the middle of
the results, then return a different item that was outside the filter. The
first item drops out. The second now qualifies, but its sort position may be
beyond the loaded pages. Keep paging and check for missing or duplicate items.

## Capabilities and exercises

| Capability | Exercise |
| --- | --- |
| Relay fragments | Reuse item and member summaries, loan cards, and availability indicators across views. |
| Batch data loading | Load categories, current loans, and borrowers for a page of equipment, or loan counts for a page of members. |
| Paginated connections | Page through equipment, members, all loans, and the history of one item or member. |
| Nested connections | Preview each member's active loans within the directory. |
| Expected errors | Explain why checkout failed when an item is unavailable, a member already has five active loans, or a due date is invalid. |
| Unexpected errors | Handle a server failure in an item's loan history while keeping the item details usable. |
| Mutations | Check out or return an item, extend a loan, edit equipment, or suspend a member. |
| Optimistic updates | Show a return, condition change, or new due date before the server confirms it. |
| Optimistic rollback | Undo the losing checkout when two sessions claim the same item. |
| Cache consistency | Follow a return through item and member details, filtered loan lists, and overview counts. |
| Stale data | Try to borrow an item that still looks available after another tab checked it out. |
| Partial rendering | Show item details while lending history is still loading. |
| Subscriptions (stretch goal) | Update availability, recent activity, and overdue counts across open sessions. |

## Scope

Start with reproducible synthetic data large enough to exercise pagination.
For example, seed 250 items across 12 categories, 80 members, several years of
history with 5,000 past loans, and 50 active loans, 10 of them overdue.
Optional development controls could delay or fail selected operations or
simulate another administrator checking items out and returning them.

Initially, work with the seeded equipment and leave creation and deletion out.
Authentication, authorization, multiple tenants, audit logging, image uploads,
reservations, notifications, fines, payments, and external integrations are out
of scope. Subscriptions can wait until the other exercises work.
