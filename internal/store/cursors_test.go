package store_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

func TestNameCursors(t *testing.T) {
	member := store.Member{ID: identity.MemberID{15: 1}, Name: "Alex: Lee"}
	item := store.Equipment{ID: identity.EquipmentID{15: 1}, Name: member.Name}
	members := store.ListMembersParams{Search: "Lee", PageSize: 10}
	members.SetAfter(member.ListMembersCursor())
	want := store.ListMembersParams{
		Search:    "Lee",
		PageSize:  10,
		AfterID:   &member.ID,
		AfterName: member.Name,
	}
	require.Equal(t, want, members)

	var equipment store.ListEquipmentParams
	equipment.SetAfter(item.ListEquipmentCursor())
	require.Equal(t, &item.ID, equipment.AfterID)
	require.Equal(t, item.Name, equipment.AfterName)
}

func TestLoanCursors(t *testing.T) {
	row := store.Loan{ID: identity.LoanID{15: 42}, CheckedOutAt: 1725460000000000}
	require.Equal(t, row.ListLoansCursor(), row.HistoryByMemberIDsCursor())
	require.Equal(t, row.ListLoansCursor(), row.ActiveLoansByMemberIDsCursor())
	require.Equal(t, row.ListLoansCursor(), row.HistoryByEquipmentIDsCursor())

	var loans store.ListLoansParams
	var members store.HistoryByMemberIDsParams
	var active store.ActiveLoansByMemberIDsParams
	var equipment store.HistoryByEquipmentIDsParams
	loans.SetAfter(row.ListLoansCursor())
	members.SetAfter(row.ListLoansCursor())
	active.SetAfter(row.ListLoansCursor())
	equipment.SetAfter(row.ListLoansCursor())
	require.Equal(t, &row.ID, loans.AfterID)
	require.Equal(t, &row.ID, members.AfterID)
	require.Equal(t, &row.ID, active.AfterID)
	require.Equal(t, &row.ID, equipment.AfterID)
	require.Equal(t, row.CheckedOutAt, loans.AfterTime)
	require.Equal(t, row.CheckedOutAt, members.AfterTime)
	require.Equal(t, row.CheckedOutAt, active.AfterTime)
	require.Equal(t, row.CheckedOutAt, equipment.AfterTime)
}
