// Command app は、注文の API を動かす。部品の組み立ては、ここだけで行う。
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/s-ikezawa/go-project-template/internal/adapter/httpapi"
	"github.com/s-ikezawa/go-project-template/internal/adapter/memory"
	"github.com/s-ikezawa/go-project-template/internal/domain"
	"github.com/s-ikezawa/go-project-template/internal/usecase"
)

const (
	readHeaderTimeout = 5 * time.Second
	shutdownTimeout   = 10 * time.Second
)

func main() {
	addr := flag.String("addr", "localhost:8080", "待ち受けるアドレス")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, *addr, logger)
	stop()
	if err != nil {
		logger.Error("app failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, addr string, logger *slog.Logger) error {
	handler, err := newHandler(logger)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.InfoContext(ctx, "listening", "addr", listener.Addr().String())
	return serve(ctx, listener, handler)
}

// newHandler は、部品を組み立てる。保存先を変えるときは、ここを変える。
func newHandler(logger *slog.Logger) (http.Handler, error) {
	stock, err := domain.NewStock("sample", 10)
	if err != nil {
		return nil, fmt.Errorf("sample stock: %w", err)
	}
	orders := usecase.NewOrders(memory.NewStore(stock), rand.Text)
	return httpapi.New(orders, logger), nil
}

// serve は、ctx が終わるまで要求を受け、受けている分を終わらせてから戻る。
func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: readHeaderTimeout}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()

	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-failed; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
