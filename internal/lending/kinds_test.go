package lending

import (
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"

	"github.com/wyattanderson/lending-library/internal/framework/identity"
)

func TestNodeIDRoundTrip(t *testing.T) {
	const text = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	raw := ulid.MustParse(text)
	for encoded, id := range map[string]identity.NodeID{
		"cat_" + text:                    CategoryID(raw).NodeID(),
		"eqp_" + text:                    EquipmentID(raw).NodeID(),
		"mem_" + text:                    MemberID(raw).NodeID(),
		"lon_" + text:                    LoanID(raw).NodeID(),
		"act_" + text:                    ActivityID(raw).NodeID(),
		"ovw_00000000000000000000000000": identity.SingletonID[WorkshopOverviewKind](),
	} {
		require.Equal(t, encoded, id.String())
		var decoded identity.NodeID
		require.NoError(t, decoded.UnmarshalGQL(encoded))
		require.Equal(t, id, decoded)
	}
}
