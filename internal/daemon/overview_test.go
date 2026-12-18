package daemon

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
)

func addActivity(t *testing.T, db *sql.DB) {
	t.Helper()
	saw, drill, past := identity.LoanID{15: 1}, identity.LoanID{15: 2}, identity.LoanID{15: 3}
	_, err := db.ExecContext(t.Context(), "UPDATE loans SET member_id = ? WHERE id = ?",
		identity.MemberID{15: 3}, saw)
	require.NoError(t, err)
	// Both current checkouts happened at the same time. The saw's due date
	// changed twice, so even its first extension has a historical due date.
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO lending_activity (id, loan_id, kind, occurred_at, due_at) VALUES
			(?, ?, 'CHECKED_OUT', 1, 2),
			(?, ?, 'RETURNED', 3, 2),
			(?, ?, 'CHECKED_OUT', 4, 5),
			(?, ?, 'CHECKED_OUT', 4, 8),
			(?, ?, 'EXTENDED', 5, 9),
			(?, ?, 'EXTENDED', 6, 4102444800000000)`,
		identity.LendingActivityID{15: 1}, past,
		identity.LendingActivityID{15: 2}, past,
		identity.LendingActivityID{15: 3}, drill,
		identity.LendingActivityID{15: 4}, saw,
		identity.LendingActivityID{15: 5}, saw,
		identity.LendingActivityID{15: 6}, saw)
	require.NoError(t, err)
}

func TestOverviewCounts(t *testing.T) {
	db, run := workshopQuery(t, false)
	addEquipment(t, db)
	body := run(map[string]any{"query": `{
		overview {
			id equipmentCount availableEquipmentCount equipmentUnderMaintenanceCount
			memberCount loanCount activeLoanCount overdueLoanCount
		}
		again: node(id:"ovw_00000000000000000000000000") {
			__typename ... on WorkshopOverview { late: overdueLoanCount }
		}
		unknown: node(id:"ovw_00000000000000000000000001") { id }
		loans(filter:OVERDUE) { totalCount edges { node { isOverdue } } }
	}`}, "GetOverview", "CountLoans", "ListLoans")
	require.JSONEq(t, `{"data":{
		"overview":{"id":"ovw_00000000000000000000000000","equipmentCount":6,
			"availableEquipmentCount":3,"equipmentUnderMaintenanceCount":1,
			"memberCount":3,"loanCount":3,"activeLoanCount":2,"overdueLoanCount":1},
		"again":{"__typename":"WorkshopOverview","late":1},"unknown":null,
		"loans":{"totalCount":1,"edges":[{"node":{"isOverdue":true}}]}
	}}`, body)

	_, err := db.ExecContext(
		t.Context(),
		"UPDATE loans SET returned_at = 7 WHERE id = ?",
		identity.LoanID{15: 2},
	)
	require.NoError(t, err)
	require.JSONEq(t, `{"data":{"summary":{"loanCount":3,"activeLoanCount":1,
		"overdueLoanCount":0,"availableEquipmentCount":4},"loans":{"edges":[]}}}`,
		run(map[string]any{"query": `{
			summary: overview { loanCount activeLoanCount overdueLoanCount availableEquipmentCount }
			loans(filter:OVERDUE) { edges { node { id } } }
		}`}, "GetOverview", "ListLoans"))
}

func TestOverviewActivityBatches(t *testing.T) {
	db, run := workshopQuery(t, false)
	addActivity(t, db)
	body := run(map[string]any{"query": `{
		overview {
			events: recentActivity(limit:5) {
				kind loan { borrower { name } equipment { assetTag } status }
			}
		}
	}`}, "RecentActivity", "LoansByIDs", "MembersByIDs", "EquipmentByIDs")
	const saw = `{"borrower":{"name":"Sam"},"equipment":{"assetTag":"B"},"status":"ACTIVE"}`
	require.JSONEq(t, `{"data":{"overview":{"events":[
		{"kind":"EXTENDED","loan":`+saw+`},
		{"kind":"EXTENDED","loan":`+saw+`},
		{"kind":"CHECKED_OUT","loan":`+saw+`},
		{"kind":"CHECKED_OUT","loan":{"borrower":{"name":"Alex: Lee"},"equipment":{"assetTag":"A"},"status":"ACTIVE"}},
		{"kind":"RETURNED","loan":{"borrower":{"name":"Alex: Lee"},"equipment":{"assetTag":"A"},"status":"RETURNED"}}
	]}}}`, body)

	require.JSONEq(t, `{"data":{"node":{"__typename":"LendingActivity","kind":"EXTENDED",
		"occurredAt":"1970-01-01T00:00:00.000005Z","dueAt":"1970-01-01T00:00:00.000009Z",
		"loan":{"dueAt":"2100-01-01T00:00:00Z","isOverdue":false}}}}`, run(map[string]any{
		"query": `{ node(id:"act_00000000000000000000000005") {
				__typename ... on LendingActivity { kind occurredAt dueAt loan { dueAt isOverdue } }
			} }`,
	}, "ActivitiesByIDs", "LoansByIDs"))
}

func TestOverviewSelections(t *testing.T) {
	db, run := workshopQuery(t, false)
	require.JSONEq(t, `{"data":{"overview":{"recentActivity":[]},"node":null}}`,
		run(map[string]any{"query": `{
			overview { recentActivity { loan { id } } }
			node(id:"act_00000000000000000000000005") { id }
		}`}, "RecentActivity", "ActivitiesByIDs"))
	addActivity(t, db)
	require.JSONEq(t, `{"data":{"overview":{"recentActivity":[]},
		"counts":{"loanCount":3},"node":{"events":[{"id":"act_00000000000000000000000006"}]}}}`,
		run(map[string]any{"query": `{
			overview { recentActivity(limit:0) { id } }
			counts: overview { loanCount }
			node(id:"ovw_00000000000000000000000000") {
				... on WorkshopOverview { events: recentActivity(limit:1) { id loan @skip(if:true) { id } } }
			}
		}`}, "GetOverview", "RecentActivity"))
	require.Contains(t, run(map[string]any{"query": `{
		overview { recentActivity(limit:-1) { id } }
	}`}), "limit must be non-negative")
}

func TestOverviewRelay(t *testing.T) {
	db, run := workshopQuery(t, true)
	addActivity(t, db)
	// Separate the feed and overdue preview keys so each branch always
	// executes its own equipment and borrower batch, in either order.
	_, err := db.ExecContext(
		t.Context(),
		"UPDATE loans SET due_at = 4102444800000000 WHERE id = ?",
		identity.LoanID{15: 2},
	)
	require.NoError(t, err)
	addEquipment(t, db)
	for i := byte(4); i <= 9; i++ {
		item := identity.EquipmentID{15: i + 10}
		_, err := db.ExecContext(t.Context(), `
			INSERT INTO equipment (id, asset_tag, name, category_id) VALUES (?, ?, 'Kit', zeroblob(16))`, item, item.String())
		require.NoError(t, err)
		_, err = db.ExecContext(t.Context(), `
			INSERT INTO loans (id, equipment_id, member_id, checked_out_at, due_at) VALUES (?, ?, ?, 8, 9)`,
			identity.LoanID{15: i}, item, identity.MemberID{15: 2})
		require.NoError(t, err)
	}
	body := run(relayRequest(t, "indexQuery", nil), "GetOverview", "RecentActivity", "LoansByIDs",
		"ListLoans", "MembersByIDs", "EquipmentByIDs", "MembersByIDs", "EquipmentByIDs")
	var response struct {
		Data struct {
			Overview struct {
				ID                                                                      string
				EquipmentCount, AvailableEquipmentCount, EquipmentUnderMaintenanceCount int
				LoanCount, ActiveLoanCount, OverdueLoanCount, MemberCount               int
				RecentActivity                                                          []struct {
					ID, Kind, DueAt string
					Loan            loanNode
				}
			}
			Loans loanPage
		}
		Errors []json.RawMessage
	}
	require.NoError(t, json.Unmarshal([]byte(body), &response))
	require.Empty(t, response.Errors, body)
	overview := response.Data.Overview
	require.Equal(t, "ovw_00000000000000000000000000", overview.ID)
	require.Equal(t, 12, overview.EquipmentCount)
	require.Equal(t, 3, overview.AvailableEquipmentCount)
	require.Equal(t, 1, overview.EquipmentUnderMaintenanceCount)
	require.Equal(t, 3, overview.MemberCount)
	require.Equal(t, 9, overview.LoanCount)
	require.Equal(t, 8, overview.ActiveLoanCount)
	require.Equal(t, 6, overview.OverdueLoanCount)
	require.Len(t, response.Data.Loans.Edges, 5)
	for _, edge := range response.Data.Loans.Edges {
		require.True(t, edge.Node.IsOverdue)
		require.Equal(t, "Kit", edge.Node.Equipment.Name)
	}
	events := overview.RecentActivity
	require.Len(t, events, 5)
	require.Equal(t, "act_00000000000000000000000006", events[0].ID)
	require.Equal(t, "EXTENDED", events[1].Kind)
	require.Equal(t, "1970-01-01T00:00:00.000009Z", events[1].DueAt)
	require.Equal(t, "2100-01-01T00:00:00Z", events[1].Loan.DueAt)
	require.Equal(t, "Sam", events[1].Loan.Borrower.Name)
	require.NotNil(t, events[4].Loan.ReturnedAt)
}
