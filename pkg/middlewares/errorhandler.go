// Package middlewares contains shared Echo middlewares.
package middlewares

import (
	stderrors "errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"

	"github.com/SashaVasal/stroy_material_parser/pkg/errors"
)

// ErrorHandler maps typed AppErrors to HTTP responses. Controllers never
// build error responses themselves — they `return err` raw.
func ErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}

	var appErr *errors.AppError
	if stderrors.As(err, &appErr) {
		if appErr.StatusCode >= 500 {
			log.Error().Err(err).Str("path", c.Path()).Msg("request failed")
		}
		_ = c.JSON(appErr.StatusCode, appErr)
		return
	}

	var httpErr *echo.HTTPError
	if stderrors.As(err, &httpErr) {
		_ = c.JSON(httpErr.Code, map[string]any{"code": "HTTP", "message": httpErr.Message})
		return
	}

	log.Error().Err(err).Str("path", c.Path()).Msg("unhandled error")
	_ = c.JSON(http.StatusInternalServerError, errors.ErrInternalServerError)
}
