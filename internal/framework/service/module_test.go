package service

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/fx/fxtest"
)

func TestDatabaseRequiresExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.db")
	lc := fxtest.NewLifecycle(t)
	_, err := newDatabase(
		lc,
		Config{Database: Database{Path: path}},
		noop.NewTracerProvider(),
	)
	require.NoError(t, err)
	require.ErrorContains(t, lc.Start(t.Context()), "run Atlas migrations first")
	assert.NoFileExists(t, path)
}
