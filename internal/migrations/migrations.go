package migrations

import "embed"

// FS contains the reviewed, versioned PostgreSQL migrations used by the
// explicit migration command. The API process never mutates its schema.
//
//go:embed *.sql
var FS embed.FS
