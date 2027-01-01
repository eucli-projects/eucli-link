package euclilink

import "embed"

// EmbeddedDocs embeds offline guide documents directly into thin CLI binaries.
//
//go:embed docs/overview.md docs/usage.md docs/admin.md
var EmbeddedDocs embed.FS

// EmbeddedVersion embeds version.json so all three binaries report one single source of truth version.
//
//go:embed version.json
var EmbeddedVersion []byte
