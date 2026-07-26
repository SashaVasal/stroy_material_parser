// Package factory wires the catalog module's dependencies together.
package factory

import (
	"database/sql"

	"github.com/labstack/echo/v4"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/catalog/internal/adapter/controller"
	"github.com/SashaVasal/stroy_material_parser/modules/catalog/internal/adapter/repository"
	"github.com/SashaVasal/stroy_material_parser/modules/catalog/internal/service"
)

// ModuleConfig lists ALL external dependencies of the module.
type ModuleConfig struct {
	DB *sql.DB
}

func NewModule(config ModuleConfig) *catalog.Module {
	repo := repository.NewCatalogRepository(config.DB)
	svc := service.NewCatalogService(repo)

	return &catalog.Module{
		Service: svc,
		RegisterController: func(e *echo.Group) {
			controller.NewCatalogController(e, svc)
		},
	}
}
