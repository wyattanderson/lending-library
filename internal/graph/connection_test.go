package graph

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/identity"
	"github.com/wyattanderson/lending-library/internal/store"
)

// Exercise gqlgen's argument bindings independently of the SQL resolvers,
// including connections whose resolvers are still stubs.
func TestConnectionArguments(t *testing.T) {
	schema := NewExecutableSchema(Config{}).Schema()
	members := schema.Query.Fields.ForName("members")
	require.Equal(t, "String", members.Arguments.ForName("after").Type.String())
	require.Equal(t, "String!", schema.Types["MemberEdge"].Fields.ForName("cursor").Type.String())

	ec := &executionContext{}
	member := (store.Member{ID: identity.MemberID{15: 1}, Name: "Alex: Lee"}).ListMembersCursor()
	item := (store.Equipment{ID: identity.EquipmentID{15: 1}, Name: "Alex: Lee"}).ListEquipmentCursor()
	loan := (store.Loan{ID: identity.LoanID{15: 1}, CheckedOutAt: 42}).ListLoansCursor()
	m, err := member.Encode()
	require.NoError(t, err)
	e, err := item.Encode()
	require.NoError(t, err)
	l, err := loan.Encode()
	require.NoError(t, err)

	type parseArgs func(context.Context, map[string]any) (map[string]any, error)
	for _, tc := range []struct {
		name        string
		parse       parseArgs
		text, wrong string
		want        any
	}{
		{"members", ec.field_Query_members_args, m, e, &member},
		{"equipment", ec.field_Query_equipment_args, e, m, &item},
		{"loans", ec.field_Query_loans_args, l, m, &loan},
		{"active loans", ec.field_Member_activeLoans_args, l, e, &loan},
		{"member history", ec.field_Member_loanHistory_args, l, m, &loan},
		{"equipment history", ec.field_Equipment_loanHistory_args, l, e, &loan},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, err := tc.parse(t.Context(), map[string]any{"after": tc.text})
			require.NoError(t, err)
			require.Equal(t, tc.want, args["after"])
			_, err = tc.parse(t.Context(), map[string]any{"after": tc.wrong})
			require.Error(t, err)
			for _, input := range []map[string]any{{}, {"after": nil}} {
				args, err = tc.parse(t.Context(), input)
				require.NoError(t, err)
				require.IsType(t, tc.want, args["after"])
				require.Nil(t, args["after"])
			}
		})
	}
}
