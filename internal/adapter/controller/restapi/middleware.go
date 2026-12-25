package restapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

const (
	maxBodyBytes      = 1 << 20
	maxRequestIDBytes = 128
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

// requestLog を無名関数にすると、contextcheck が、関係のない cmd の行を指摘する。
type requestLog struct{ logger *slog.Logger }

func (l requestLog) write(c *echo.Context, v middleware.RequestLoggerValues) error {
	ctx := c.Request().Context()
	level := slog.LevelInfo
	// 相手が途中で切った要求も 500 番台になるが、こちらの失敗ではない
	if v.Status >= http.StatusInternalServerError && !errors.Is(ctx.Err(), context.Canceled) {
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
