package migrations

import "embed"

// FS embeds all PostgreSQL migration SQL files.
//
//go:embed *.sql
var FS embed.FS
