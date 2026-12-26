package bad

import "log/slog"

var _ = slog.Default() // want use of `slog.Default` forbidden
