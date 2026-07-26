// Package web implements the Web module: the server-rendered frontend
// (HTML + htmx) as an inbound adapter over the catalog search core.
package web

import "github.com/labstack/echo/v4"

// Module is the deployable unit of this bounded context.
type Module struct {
	RegisterController func(*echo.Echo)
}

func (m *Module) RegisterHTTPHandlers(e *echo.Echo) {
	if m.RegisterController != nil {
		m.RegisterController(e)
	}
}
