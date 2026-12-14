// Package ui embeds the Vite production build.
package ui

import "embed"

// Assets contains dist/site and dist/queries.json after mise run ui:build. The tracked .gitkeep
// allows Go-only development before the first frontend build.
//
//go:embed dist/*
var Assets embed.FS
