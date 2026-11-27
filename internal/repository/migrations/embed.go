package migrations

import "embed"

// FS تمام فایل‌های SQL مایگریشن را درون باینری Go تعبیه می‌کند.
//
//go:embed *.sql
var FS embed.FS