// Package identity defines model-specific ULIDs stored as 16-byte SQLite blobs.
package identity

import (
	"database/sql/driver"

	"github.com/oklog/ulid/v2"
)

// Kind distinguishes IDs at compile time without adding bytes to their representation.
type Kind interface {
	Prefix() string
}

// ID is a ULID belonging to one kind of record.
type ID[K Kind] [16]byte

// ULID returns the underlying identifier.
func (id ID[K]) ULID() ulid.ULID {
	return ulid.ULID(id)
}

// String returns the canonical ULID without a kind prefix.
func (id ID[K]) String() string {
	return id.ULID().String()
}

// Scan implements sql.Scanner.
func (id *ID[K]) Scan(src any) error {
	var raw ulid.ULID
	if err := raw.Scan(src); err != nil {
		return err
	}
	*id = ID[K](raw)
	return nil
}

// Value implements driver.Valuer.
func (id ID[K]) Value() (driver.Value, error) {
	return id.ULID().Value()
}
