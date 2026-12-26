package bad

import "log/slog"

func _() {
	slog.Info("a") // want default logger should not be used
}
