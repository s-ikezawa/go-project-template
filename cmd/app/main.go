// Command app は、注文の API を動かす。部品の組み立ては、ここだけで行う。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/s-ikezawa/go-project-template/modules/inventory"
	"github.com/s-ikezawa/go-project-template/modules/ordering"
	"github.com/s-ikezawa/go-project-template/shared/httpserver"
)

const (
	// 途中で止まった相手の接続が、残り続けないようにする
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 10 * time.Second
	idleTimeout       = 2 * time.Minute
	// 応答を書き終えるまでの上限。長く送り続ける応答を足すときは、その処理だけ http.ResponseController で延ばす
	writeTimeout = 30 * time.Second
	// 受けている要求を終わらせられるように、httpserver.RequestTimeout より長くする。writeTimeout も同じ
	shutdownTimeout = 25 * time.Second
	// 途中で止まった処理の続きを進める間隔と、1回にかけてよい時間
	resumeInterval = 10 * time.Second
	resumeTimeout  = time.Minute
)

func main() {
	addr := flag.String("addr", "localhost:8080", "待ち受けるアドレス")
	priceURL := flag.String("price-url", "", "価格サービスの URL。空なら、決まった価格を使う")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// 停止を待つ間にもう一度 Ctrl-C を押すと、すぐに終わるようにする
	context.AfterFunc(ctx, stop)
	err := run(ctx, *addr, *priceURL, logger)
	stop()
	if err != nil {
		logger.Error("app failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, addr, priceURL string, logger *slog.Logger) error {
	a, err := newApp(priceURL, logger)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.InfoContext(ctx, "listening", "addr", listener.Addr().String())

	resumeCtx, stopResume := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() { repeat(resumeCtx, resumeInterval, a.resume, logger) })
	defer wg.Wait()
	defer stopResume()
	return serve(ctx, listener, newServer(a.handler, logger))
}

// repeat は、ctx が終わるまで、f をすぐに1回と、そのあと interval ごとに動かす。
func repeat(ctx context.Context, interval time.Duration, f func(ctx context.Context) error, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		runCtx, cancel := context.WithTimeout(ctx, resumeTimeout)
		// 止めるために中断した分は、次に起動したときに続きを進めるので、失敗として記録しない
		if err := f(runCtx); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "resume failed", "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// app は、組み立てたプログラム。
type app struct {
	handler http.Handler
	// resume は、途中で止まった処理の続きを進める
	resume func(ctx context.Context) error
}

// newApp は、モジュールを組み立てて、つなぐ。
func newApp(priceURL string, logger *slog.Logger) (app, error) {
	stocks, err := inventory.New(inventory.Config{InitialStocks: map[string]int{"sample": 10}})
	if err != nil {
		return app{}, fmt.Errorf("inventory: %w", err)
	}
	orders, err := ordering.New(ordering.Config{
		Inventory: orderingInventory{stocks: stocks}, Logger: logger, PriceURL: priceURL,
	})
	if err != nil {
		return app{}, fmt.Errorf("ordering: %w", err)
	}
	return app{handler: httpserver.New(logger, orders, stocks), resume: orders.Resume}, nil
}

// serve は、ctx が終わるまで要求を受け、受けている分を終わらせてから戻る。
func serve(ctx context.Context, listener net.Listener, server *http.Server) error {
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

func newServer(handler http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		// サーバー自身の記録も、同じ形で出す
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
}
