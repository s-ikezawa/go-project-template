package restapi

import (
	"mime"

	"github.com/labstack/echo/v5"
)

// bindJSON は、JSON の本文を読む。echo.BindBody だけだと、XML も受けてしまう。
func bindJSON(c *echo.Context, target any) error {
	mediaType, _, err := mime.ParseMediaType(c.Request().Header.Get(echo.HeaderContentType))
	if err != nil || mediaType != echo.MIMEApplicationJSON {
		return echo.ErrUnsupportedMediaType
	}
	return echo.BindBody(c, target)
}
