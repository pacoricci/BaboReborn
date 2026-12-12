package storage

import "embed"

//go:embed migrations/*/*.sql
var migrations embed.FS

//go:embed restore_validation.sql
var validateRestoredSchema string
