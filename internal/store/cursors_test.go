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
	m, err := member.ListMembersCursor().Encode()
	require.NoError(t, err)
	e, err := item.ListEquipmentCursor().Encode()
	require.NoError(t, err)

	members := store.ListMembersParams{Search: "Lee", PageSize: 10}
	require.NoError(t, members.SetAfter(m))
	want := store.ListMembersParams{
		Search:    "Lee",
		PageSize:  10,
		AfterID:   &member.ID,
		AfterName: member.Name,
	}
	require.Equal(t, want, members)

	require.Error(t, members.SetAfter(e))
	require.Equal(t, want, members)

	var equipment store.ListEquipmentParams
	require.NoError(t, equipment.SetAfter(e))
	require.Equal(t, &item.ID, equipment.AfterID)
	require.Equal(t, item.Name, equipment.AfterName)
	require.Error(t, equipment.SetAfter(m))
}

func TestLoanCursors(t *testing.T) {
	row := store.Loan{ID: identity.LoanID{15: 42}, CheckedOutAt: 1725460000000000}
	text, err := row.ListLoansCursor().Encode()
	require.NoError(t, err)
	require.Equal(t, row.ListLoansCursor(), row.HistoryByMemberIDsCursor())
	require.Equal(t, row.ListLoansCursor(), row.HistoryByEquipmentIDsCursor())

	var loans store.ListLoansParams
	var members store.HistoryByMemberIDsParams
	var equipment store.HistoryByEquipmentIDsParams
	require.NoError(t, loans.SetAfter(text))
	require.NoError(t, members.SetAfter(text))
	require.NoError(t, equipment.SetAfter(text))
	require.Equal(t, &row.ID, loans.AfterID)
	require.Equal(t, &row.ID, members.AfterID)
	require.Equal(t, &row.ID, equipment.AfterID)
	require.Equal(t, row.CheckedOutAt, loans.AfterTime)
	require.Equal(t, row.CheckedOutAt, members.AfterTime)
	require.Equal(t, row.CheckedOutAt, equipment.AfterTime)
}
