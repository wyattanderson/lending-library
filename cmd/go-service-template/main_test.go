package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersion(t *testing.T) {
	var output bytes.Buffer
	cmd := newCommand()
	cmd.Writer = &output
	require.NoError(t, cmd.Run(t.Context(), []string{"go-service-template", "--version"}))
	assert.Contains(t, output.String(), version)
}

func TestExitCodes(t *testing.T) {
	assert.Equal(t, 2, run([]string{"go-service-template", "serve", "unexpected"}))
	assert.Equal(
		t,
		1,
		run([]string{"go-service-template", "serve", "--config", "/nonexistent/config.yaml"}),
	)
}
