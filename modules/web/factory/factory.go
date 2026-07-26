// Package factory wires the web module's dependencies together.
package factory

import (
	"github.com/labstack/echo/v4"

	"github.com/SashaVasal/stroy_material_parser/modules/web"
	"github.com/SashaVasal/stroy_material_parser/modules/web/internal/adapter/controller"
	"github.com/SashaVasal/stroy_material_parser/modules/web/internal/ports"
)

// ModuleConfig lists ALL external dependencies. The catalog dep comes in as
// a port, injected by the caller (cmd/).
type ModuleConfig struct {
	SearchPort ports.ISearchPort
}

func NewModule(config ModuleConfig) *web.Module {
	return &web.Module{
		RegisterController: func(e *echo.Echo) {
			controller.NewWebController(e, config.SearchPort)
		},
	}
}
