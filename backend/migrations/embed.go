package migrations

import "embed"

// FS contiene las migraciones SQL de goose embebidas en el binario de Khronos.
//
//go:embed *.sql
var FS embed.FS
