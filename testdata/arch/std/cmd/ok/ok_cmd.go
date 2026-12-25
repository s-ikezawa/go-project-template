package main

import (
	"context"
	"log/slog"
	"os"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	logger.InfoContext(context.Background(), "start", "env", os.Getenv("ENV"))
}
