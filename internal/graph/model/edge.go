package model

import "github.com/wyattanderson/lending-library/internal/relay"

type (
	// Edge binds generated edge aliases to the shared Relay type.
	Edge[N any] = relay.Edge[N]
	// PageInfo binds gqlgen connections to the shared page metadata.
	PageInfo = relay.PageInfo
)
