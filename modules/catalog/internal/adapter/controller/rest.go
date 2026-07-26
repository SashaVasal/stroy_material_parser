// Package controller is the REST inbound adapter of the catalog module.
package controller

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/catalog/internal/adapter/controller/dto"
)

type catalogController struct {
	catalogService catalog.ICatalogService
}

func NewCatalogController(e *echo.Group, catalogService catalog.ICatalogService) (controller *catalogController) {
	controller = &catalogController{catalogService: catalogService}
	e.GET("/search", controller.Search)
	e.GET("/stores", controller.ListStores)
	return controller
}

func (c *catalogController) Search(ctx echo.Context) (err error) {
	var req dto.SearchRequest
	if err = ctx.Bind(&req); err != nil {
		return err
	}
	items, nextCursor, err := c.catalogService.SearchProducts(req.ToSearchParams())
	if err != nil {
		return err // central middlewares.ErrorHandler maps typed errors to HTTP
	}
	_ = c.catalogService.LogSearch(req.Query, len(items))
	ctx.Response().Header().Set("X-Next-Cursor", nextCursor)
	return ctx.JSON(http.StatusOK, dto.FromSearchItemsToResponse(items, nextCursor))
}

func (c *catalogController) ListStores(ctx echo.Context) (err error) {
	stores, err := c.catalogService.ListStores()
	if err != nil {
		return err
	}
	return ctx.JSON(http.StatusOK, dto.FromStoreListToResponse(stores))
}
