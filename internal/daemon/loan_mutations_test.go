package daemon

import (
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
)

const (
	spareID = "eqp_00000000000000000000000002"
	samID   = "mem_00000000000000000000000003"
	due     = "2099-01-02T23:59:59.999Z"
)

func checkoutInput(item, member, dueAt string) map[string]any {
	return map[string]any{"input": map[string]string{
		"equipmentId": item, "memberId": member, "dueAt": dueAt,
	}}
}

func TestLoanMutationRelay(t *testing.T) {
	db, run := workshopQuery(t, true)
	addEquipment(t, db)
	type item struct {
		Availability, Condition string
		CurrentLoan             *loanNode
		LoanHistory             loanPage
	}
	type payload struct {
		Type      string `json:"__typename"`
		Message   string
		Equipment item
		Loan      struct {
			ID         string
			ReturnedAt *string
			Equipment  item
			Borrower   struct{ ActiveLoanCount int }
		}
	}
	const checkout = "LoanActionsCheckoutMutation"
	const giveBack = "LoanActionsReturnMutation"
	mutate := func(name string, vars map[string]any, queries ...string) payload {
		t.Helper()
		body := run(relayRequest(t, name, vars), queries...)
		var result struct {
			Data   struct{ CheckOutEquipment, ReturnLoan payload }
			Errors []json.RawMessage
		}
		require.NoError(t, json.Unmarshal([]byte(body), &result))
		require.Empty(t, result.Errors, body)
		if name == checkout {
			return result.Data.CheckOutEquipment
		}
		return result.Data.ReturnLoan
	}
	opened := mutate(
		checkout,
		checkoutInput(spareID, samID, due),
		"checkoutState",
		"insertLoan",
		"insertActivity",
		"EquipmentByIDs",
		"MembersByIDs",
		"ActiveLoanCountsByMemberIDs",
		"CurrentLoansByEquipmentIDs",
		"HistoryByEquipmentIDs",
		"LoanCountsByEquipmentIDs",
	)
	require.Equal(t, "LoanChange", opened.Type)
	require.Equal(t, 1, opened.Loan.Borrower.ActiveLoanCount)
	itemOut := opened.Loan.Equipment
	require.Equal(t, "ON_LOAN", itemOut.Availability)
	require.NotNil(t, itemOut.CurrentLoan)
	require.Equal(t, opened.Loan.ID, itemOut.CurrentLoan.ID)
	require.Equal(t, due, itemOut.CurrentLoan.DueAt)
	require.Equal(t, samID, itemOut.CurrentLoan.Borrower.ID)
	require.Equal(t, 1, itemOut.LoanHistory.TotalCount)
	require.Len(t, itemOut.LoanHistory.Edges, 1)
	require.Equal(t, *itemOut.CurrentLoan, itemOut.LoanHistory.Edges[0].Node)

	conflict := mutate(
		checkout,
		checkoutInput(spareID, alexID, due),
		"checkoutState",
		"EquipmentByIDs",
		"CurrentLoansByEquipmentIDs",
		"MembersByIDs",
		"HistoryByEquipmentIDs",
		"LoanCountsByEquipmentIDs",
	)
	require.Equal(t, "EquipmentOnLoanError", conflict.Type)
	require.NotEmpty(t, conflict.Message)
	require.Equal(t, itemOut, conflict.Equipment)

	vars := map[string]any{"loanId": opened.Loan.ID, "condition": "UNDER_MAINTENANCE"}
	closed := mutate(
		giveBack,
		vars,
		"returnLoan",
		"UpdateEquipment",
		"insertActivity",
		"EquipmentByIDs",
		"MembersByIDs",
		"ActiveLoanCountsByMemberIDs",
		"HistoryByEquipmentIDs",
		"LoanCountsByEquipmentIDs",
	)
	require.Equal(t, "LoanChange", closed.Type)
	require.NotNil(t, closed.Loan.ReturnedAt)
	require.Zero(t, closed.Loan.Borrower.ActiveLoanCount)
	back := closed.Loan.Equipment
	require.Equal(t, "UNDER_MAINTENANCE", back.Condition)
	require.Equal(t, "UNDER_MAINTENANCE", back.Availability)
	require.Nil(t, back.CurrentLoan)
	require.Len(t, back.LoanHistory.Edges, 1)
	require.Equal(t, closed.Loan.ReturnedAt, back.LoanHistory.Edges[0].Node.ReturnedAt)

	vars["condition"] = "SERVICEABLE"
	again := mutate(giveBack, vars, "returnLoan", "GetLoan", "EquipmentByIDs", "MembersByIDs",
		"ActiveLoanCountsByMemberIDs", "HistoryByEquipmentIDs", "LoanCountsByEquipmentIDs")
	require.Equal(t, "LoanAlreadyReturnedError", again.Type)
	require.NotEmpty(t, again.Message)
	require.Equal(t, closed.Loan, again.Loan)
	checkEvents(t, db, 2)
}

func checkEvents(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	var total, valid int
	err := db.QueryRowContext(t.Context(), `
		SELECT count(*),count(CASE WHEN a.due_at=l.due_at AND a.occurred_at =
			CASE a.kind WHEN 'CHECKED_OUT' THEN l.checked_out_at WHEN 'RETURNED' THEN l.returned_at END THEN 1 END)
		FROM lending_activity a LEFT JOIN loans l ON l.id=a.loan_id`).Scan(&total, &valid)
	require.NoError(t, err)
	require.Equal(t, want, total)
	require.Equal(t, want, valid)
}

func TestCheckoutErrors(t *testing.T) {
	db, run := workshopQuery(t, false)
	addEquipment(t, db)
	const query = `mutation Checkout($input:CheckOutEquipmentInput!) {
		checkOutEquipment(input:$input) {
			__typename ... on UserError { message }
			... on NotFoundError { requestedId }
			... on MemberSuspendedError { member { id status } }
			... on LoanLimitReachedError { limit member { id activeLoanCount } }
			... on EquipmentUnderMaintenanceError { equipment { id condition } }
		}
	}`
	check := func(item, member, dueAt, want string, queries ...string) {
		t.Helper()
		body := run(
			map[string]any{"query": query, "variables": checkoutInput(item, member, dueAt)},
			queries...)
		var result struct {
			Data   struct{ CheckOutEquipment map[string]any }
			Errors []json.RawMessage
		}
		require.NoError(t, json.Unmarshal([]byte(body), &result))
		require.Empty(t, result.Errors, body)
		rejection := result.Data.CheckOutEquipment
		require.NotEmpty(t, rejection["message"])
		delete(rejection, "message")
		data, err := json.Marshal(rejection)
		require.NoError(t, err)
		require.JSONEq(t, want, string(data))
	}
	check(
		spareID,
		alexID,
		"2000-01-01T00:00:00Z",
		`{"__typename":"InvalidDueDateError"}`,
		"checkoutState",
	)
	const missingItem = "eqp_00000000000000000000000009"
	const missingMember = "mem_00000000000000000000000009"
	check(
		missingItem,
		alexID,
		due,
		`{"__typename":"NotFoundError","requestedId":"`+missingItem+`"}`,
		"checkoutState",
		"GetEquipment",
	)
	check(
		spareID,
		missingMember,
		due,
		`{"__typename":"NotFoundError","requestedId":"`+missingMember+`"}`,
		"checkoutState",
		"GetEquipment",
	)
	check(alexID, alexID, due, `{"__typename":"NotFoundError","requestedId":"`+alexID+`"}`)
	const suspended = "mem_00000000000000000000000002"
	check(
		spareID,
		suspended,
		due,
		`{"__typename":"MemberSuspendedError","member":{"id":"`+suspended+`","status":"SUSPENDED"}}`,
		"checkoutState",
	)
	const maintenance = "eqp_00000000000000000000000005"
	check(
		maintenance,
		samID,
		due,
		`{"__typename":"EquipmentUnderMaintenanceError","equipment":{"id":"`+maintenance+`","condition":"UNDER_MAINTENANCE"}}`,
		"checkoutState",
	)
	checkEvents(t, db, 0)

	// Alex already has two loans, one overdue. The fifth checkout is allowed.
	for i := byte(2); i <= 4; i++ {
		item := identity.EquipmentID{15: i}.NodeID().String()
		require.JSONEq(
			t,
			`{"data":{"checkOutEquipment":{"__typename":"LoanChange"}}}`,
			run(
				map[string]any{"query": query, "variables": checkoutInput(item, alexID, due)},
				"checkoutState",
				"insertLoan",
				"insertActivity",
			),
		)
	}
	_, err := db.ExecContext(
		t.Context(),
		"UPDATE equipment SET condition='SERVICEABLE' WHERE id=?",
		identity.EquipmentID{15: 5},
	)
	require.NoError(t, err)
	check(
		maintenance,
		alexID,
		due,
		`{"__typename":"LoanLimitReachedError","limit":5,"member":{"id":"`+alexID+`","activeLoanCount":5}}`,
		"checkoutState",
		"ActiveLoanCountsByMemberIDs",
	)
	checkEvents(t, db, 3)
}

func TestSerialLoanChanges(t *testing.T) {
	db, run := workshopQuery(t, false)
	// Return the overdue drill without changing its condition, then lend
	// it again in the same operation. Each payload gets its own read scope.
	body := run(
		map[string]any{"query": `mutation {
		back:returnLoan(loanId:"lon_00000000000000000000000002") { ...Change }
		out:checkOutEquipment(input:{
			equipmentId:"eqp_00000000000000000000000000", memberId:"mem_00000000000000000000000003",
			dueAt:"2099-01-02T23:59:59.999-04:00"
		}) { ...Change }
		missing:returnLoan(loanId:"lon_00000000000000000000000009") {
			__typename ... on NotFoundError { requestedId }
		}
	}
	fragment Change on LoanChange {
		loan { status isOverdue borrower { name activeLoanCount } equipment { availability } }
		activity { kind dueAt }
		overview { availableEquipmentCount activeLoanCount overdueLoanCount loanCount }
	}`},
		"returnLoan",
		"insertActivity",
		"MembersByIDs",
		"ActiveLoanCountsByMemberIDs",
		"EquipmentByIDs",
		"CurrentLoansByEquipmentIDs",
		"GetOverview",
		"checkoutState",
		"insertLoan",
		"insertActivity",
		"MembersByIDs",
		"ActiveLoanCountsByMemberIDs",
		"EquipmentByIDs",
		"CurrentLoansByEquipmentIDs",
		"GetOverview",
		"returnLoan",
		"GetLoan",
	)
	require.JSONEq(t, `{"data":{
		"back":{
			"loan":{"status":"RETURNED","isOverdue":false,"borrower":{"name":"Alex: Lee","activeLoanCount":1},"equipment":{"availability":"AVAILABLE"}},
			"activity":{"kind":"RETURNED","dueAt":"1970-01-01T00:00:00.000005Z"},
			"overview":{"availableEquipmentCount":1,"activeLoanCount":1,"overdueLoanCount":0,"loanCount":3}
		},
		"out":{
			"loan":{"status":"ACTIVE","isOverdue":false,"borrower":{"name":"Sam","activeLoanCount":1},"equipment":{"availability":"ON_LOAN"}},
			"activity":{"kind":"CHECKED_OUT","dueAt":"2099-01-03T03:59:59.999Z"},
			"overview":{"availableEquipmentCount":0,"activeLoanCount":2,"overdueLoanCount":0,"loanCount":4}
		},
		"missing":{"__typename":"NotFoundError","requestedId":"lon_00000000000000000000000009"}
	}}`, body)
	checkEvents(t, db, 2)
}

func TestLoanMutationRollback(t *testing.T) {
	db, run := workshopQuery(t, false)
	addEquipment(t, db)
	_, err := db.ExecContext(t.Context(), `
		CREATE TRIGGER reject_event BEFORE INSERT ON lending_activity BEGIN
			SELECT RAISE(ABORT,'activity unavailable');
		END`)
	require.NoError(t, err)
	opened := run(map[string]any{
		"query":     `mutation($input:CheckOutEquipmentInput!){checkOutEquipment(input:$input){__typename}}`,
		"variables": checkoutInput(spareID, samID, due),
	}, "checkoutState", "insertLoan", "insertActivity")
	closed := run(map[string]any{"query": `mutation {
		returnLoan(loanId:"lon_00000000000000000000000002",condition:UNDER_MAINTENANCE){__typename}
	}`}, "returnLoan", "UpdateEquipment", "insertActivity")
	extended := run(map[string]any{"query": `mutation {
		extendLoan(input:{loanId:"lon_00000000000000000000000002",dueAt:"2099-01-02T23:59:59Z"}){__typename}
	}`}, "extendLoan", "insertActivity")
	for _, body := range []string{opened, closed, extended} {
		var response struct {
			Errors []json.RawMessage
			Data   json.RawMessage
		}
		require.NoError(t, json.Unmarshal([]byte(body), &response))
		require.Len(t, response.Errors, 1)
		require.JSONEq(t, "null", string(response.Data))
	}
	require.JSONEq(t, `{"data":{"overview":{"loanCount":3,"activeLoanCount":2,
		"availableEquipmentCount":3,"equipmentUnderMaintenanceCount":1,"overdueLoanCount":1}}}`,
		run(map[string]any{"query": `{ overview {
			loanCount activeLoanCount availableEquipmentCount equipmentUnderMaintenanceCount overdueLoanCount
		} }`}, "GetOverview"))
	checkEvents(t, db, 0)
}

func TestExtendLoanRelay(t *testing.T) {
	_, run := workshopQuery(t, true)
	const drill = "lon_00000000000000000000000002"
	extend := func(id, dueAt string, queries ...string) string {
		t.Helper()
		vars := map[string]any{"input": map[string]string{"loanId": id, "dueAt": dueAt}}
		return run(relayRequest(t, "LoanActionsExtendMutation", vars), queries...)
	}

	require.JSONEq(t, `{"data":{"extendLoan":{"__typename":"LoanChange",
		"loan":{"id":"`+drill+`","dueAt":"`+due+`","isOverdue":false}}}}`,
		extend(drill, due, "extendLoan", "insertActivity"))

	for _, test := range []struct {
		id, date, kind string
		queries        []string
	}{
		{alexID, due, "NotFoundError", nil},
		{"lon_00000000000000000000000009", due, "NotFoundError", []string{"extendLoan", "GetLoan"}},
		{drill, due, "InvalidDueDateError", []string{"extendLoan", "GetLoan"}},
		{drill, "2099-01-02T23:59:59.9990009Z", "InvalidDueDateError", []string{"extendLoan", "GetLoan"}},
		{drill, "2099-01-01T00:00:00Z", "InvalidDueDateError", []string{"extendLoan", "GetLoan"}},
		{"lon_00000000000000000000000003", due, "LoanAlreadyReturnedError", []string{
			"extendLoan", "GetLoan", "EquipmentByIDs", "MembersByIDs", "ActiveLoanCountsByMemberIDs",
			"CurrentLoansByEquipmentIDs", "HistoryByEquipmentIDs", "LoanCountsByEquipmentIDs",
		}},
	} {
		body := extend(test.id, test.date, test.queries...)
		var response struct {
			Data struct {
				ExtendLoan struct {
					Type    string `json:"__typename"`
					Message string
					Loan    loanNode
				}
			}
			Errors []json.RawMessage
		}
		require.NoError(t, json.Unmarshal([]byte(body), &response))
		require.Empty(t, response.Errors, body)
		result := response.Data.ExtendLoan
		require.Equal(t, test.kind, result.Type, body)
		require.NotEmpty(t, result.Message)
		if test.kind == "LoanAlreadyReturnedError" {
			require.Equal(t, test.id, result.Loan.ID)
			require.NotNil(t, result.Loan.ReturnedAt)
		}
	}
}

func TestExtendOverdueLoan(t *testing.T) {
	_, run := workshopQuery(t, false)
	extend := func(date string, queries ...string) string {
		t.Helper()
		return run(map[string]any{"query": `mutation($dueAt:Time!){
			extendLoan(input:{loanId:"lon_00000000000000000000000002",dueAt:$dueAt}){
				__typename
				... on LoanChange {
					loan { dueAt status isOverdue }
					activity { kind dueAt }
					overview { activeLoanCount overdueLoanCount }
				}
			}
		}`, "variables": map[string]string{"dueAt": date}}, queries...)
	}
	// Later than the original deadline, but still in the past.
	require.JSONEq(t, `{"data":{"extendLoan":{"__typename":"InvalidDueDateError"}}}`,
		extend("2000-01-01T00:00:00Z", "GetLoan"))
	for _, date := range []string{due, "2099-01-02T23:59:59.999001Z"} {
		require.JSONEq(t, `{"data":{"extendLoan":{"__typename":"LoanChange",
			"loan":{"dueAt":"`+date+`","status":"ACTIVE","isOverdue":false},
			"activity":{"kind":"EXTENDED","dueAt":"`+date+`"},
			"overview":{"activeLoanCount":2,"overdueLoanCount":0}}}}`,
			extend(date, "extendLoan", "insertActivity", "GetOverview"))
	}
	require.JSONEq(t, `{"data":{"overview":{"recentActivity":[
		{"kind":"EXTENDED","dueAt":"2099-01-02T23:59:59.999001Z"},
		{"kind":"EXTENDED","dueAt":"`+due+`"}
	]},"loans":{"totalCount":0}}}`, run(map[string]any{"query": `{
		overview { recentActivity { kind dueAt } }
		loans(filter:OVERDUE) { totalCount }
	}`}, "RecentActivity", "CountLoans"))
}
