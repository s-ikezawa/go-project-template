package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

const (
	maxBodyBytes      = 1 << 20
	maxRequestIDBytes = 128
	// RequestTimeout は、1つの要求の処理にかけてよい時間。サーバーの WriteTimeout より短くする。WriteTimeout は接続を切るだけで、
	// 処理は止まらず、相手に届いていないのに成功として記録される
	RequestTimeout = 20 * time.Second
)

// middlewares は、すべての API に共通の処理を、外側から順に返す。
// Recover は accessLog より内側に置く。逆にすると、panic した要求がログに残らない。
func middlewares(logger *slog.Logger) []echo.MiddlewareFunc {
	return []echo.MiddlewareFunc{
		dropLongRequestID,
		middleware.RequestID(),
		accessLog(logger),
		middleware.RecoverWithConfig(middleware.RecoverConfig{DisableStackAll: true}),
		middleware.BodyLimit(maxBodyBytes),
		middleware.ContextTimeout(RequestTimeout),
	}
}

// dropLongRequestID は、長すぎるリクエスト ID を捨てる。相手が送った値が、そのままログに入るため。
func dropLongRequestID(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		header := c.Request().Header
		if len(header.Get(echo.HeaderXRequestID)) > maxRequestIDBytes {
			header.Del(echo.HeaderXRequestID)
		}
		return next(c)
	}
}

// accessLog は、1つの要求を1行で記録する。エラーの中身もここだけで記録するので、各処理では記録しない。
// URL の ? より後ろは、秘密が入ることがあるので記録しない。
func accessLog(logger *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:   true,
		LogLatency:    true,
		LogMethod:     true,
		LogURIPath:    true,
		LogRequestID:  true,
		LogStatus:     true,
		LogValuesFunc: requestLog{logger: logger}.write,
	})
}

// requestLog は、1つの要求の結果を記録する。
type requestLog struct{ logger *slog.Logger }

func (l requestLog) write(c *echo.Context, v middleware.RequestLoggerValues) error {
	ctx := c.Request().Context()
	level := slog.LevelInfo
	// 相手が途中で切ったために中断した処理は、こちらの失敗ではない。ctx.Err() では見分けない。
	// 相手が切ったあとに、別の理由で失敗したことまで見逃す
	if v.Status >= http.StatusInternalServerError && !errors.Is(v.Error, context.Canceled) {
		level = slog.LevelError
	}
	attrs := []slog.Attr{
		slog.String("method", v.Method),
		slog.String("path", v.URIPath),
		slog.Int("status", v.Status),
		slog.Duration("latency", v.Latency),
		slog.String("request_id", v.RequestID),
	}
	if v.Error != nil {
		attrs = append(attrs, slog.Any("error", v.Error))
	}
	l.logger.LogAttrs(ctx, level, "request", attrs...)
	return nil
}
