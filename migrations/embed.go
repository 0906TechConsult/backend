package migrations

import "embed"

// FS embeds all SQL migration files into the compiled Go binary for automated startup migrations.
//
//go:embed *.sql
var FS embed.FS
