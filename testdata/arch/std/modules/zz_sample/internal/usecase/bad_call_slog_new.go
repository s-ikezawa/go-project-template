package bad

import "log/slog"

var _ = slog.New(slog.DiscardHandler) // want use of `slog.New` forbidden
