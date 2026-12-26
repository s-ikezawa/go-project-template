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
	"runtime/debug"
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
	// 途中で止まった処理の続きを進める間隔
	resumeInterval = 10 * time.Second
)

var errPanic = errors.New("panic")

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
	return serveApp(ctx, listener, a, logger)
}

// serveApp は、ctx が終わるまで a を動かす。戻るときには、要求の処理も resume も終わっている。
func serveApp(ctx context.Context, listener net.Listener, a app, logger *slog.Logger) error {
	resumeCtx, stopResume := context.WithCancel(ctx)
	var wg sync.WaitGroup
	for _, resume := range a.resumes {
		wg.Go(func() { repeat(resumeCtx, resumeInterval, resume, logger) })
	}
	defer wg.Wait()
	defer stopResume()
	return serve(ctx, listener, newServer(a.handler, logger))
}

// repeat は、ctx が終わるまで、f をすぐに1回と、そのあと interval ごとに動かす。f は、自分で時間の上限を付ける。
func repeat(ctx context.Context, interval time.Duration, f func(ctx context.Context) error, logger *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	// 次の時刻と停止が重なると、select はどちらも選ぶので、ここでも確かめる
	for ctx.Err() == nil {
		// 止めるために中断した分は、次に起動したときに続きを進めるので、失敗として記録しない
		if err := safely(ctx, f); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "resume failed", "error", err)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

// safely は、f の panic をエラーに変える。裏で動く処理の panic は、だれも受け止めず、API まで止めてしまう。
func safely(ctx context.Context, f func(ctx context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%w: %v\n%s", errPanic, r, debug.Stack())
		}
	}()
	return f(ctx)
}

// app は、組み立てたプログラム。
type app struct {
	handler http.Handler
	// resumes は、途中で止まった処理の続きを進める。モジュールごとに分ける。1つにまとめると、詰まったモジュールがほかを待たせる
	resumes []func(ctx context.Context) error
}

// newApp は、モジュールを組み立てて、つなぐ。
func newApp(priceURL string, logger *slog.Logger) (app, error) {
	stocks, err := inventory.New(inventory.Config{InitialStocks: map[string]int{"sample": 10}})
	if err != nil {
		return app{}, fmt.Errorf("inventory: %w", err)
	}
	return connect(stocks, orderingInventory{stocks: stocks}, priceURL, logger)
}

// connect は、注文のモジュールを在庫につなぐ。テストでは、途中で失敗する reservations を渡す。
func connect(
	stocks *inventory.Module, reservations ordering.Inventory, priceURL string, logger *slog.Logger,
) (app, error) {
	orders, err := ordering.New(ordering.Config{Inventory: reservations, Logger: logger, PriceURL: priceURL})
	if err != nil {
		return app{}, fmt.Errorf("ordering: %w", err)
	}
	return app{handler: httpserver.New(logger, orders, stocks), resumes: []func(context.Context) error{orders.Resume}}, nil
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
