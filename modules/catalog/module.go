package catalog

import "github.com/labstack/echo/v4"

// Module is the deployable unit of this bounded context.
type Module struct {
	Service            ICatalogService
	RegisterController func(*echo.Group)
}

func (m *Module) RegisterHTTPHandlers(e *echo.Group) {
	if m.RegisterController != nil {
		m.RegisterController(e)
	}
}
