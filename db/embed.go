package db

import "embed"

//go:embed schema/*.sql migrations/*.sql schema.lock.json
var SchemaFS embed.FS
