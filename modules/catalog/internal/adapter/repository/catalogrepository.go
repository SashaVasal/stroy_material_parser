// Package repository implements the catalog persistence port on PostgreSQL.
//
// NOTE on raw SQL fragments: full-text search (plainto_tsquery, ts_rank) and
// trigram similarity don't map onto squirrel's builder API, so search filters
// use sq.Expr(...) with raw fragments. This is a deliberate, documented
// exception — still database/sql + squirrel, no ORM.
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	sq "github.com/Masterminds/squirrel"

	"github.com/SashaVasal/stroy_material_parser/modules/catalog"
	"github.com/SashaVasal/stroy_material_parser/modules/catalog/internal/ports"
	"github.com/SashaVasal/stroy_material_parser/pkg/dbutils"
	"github.com/SashaVasal/stroy_material_parser/pkg/errors"
	"github.com/SashaVasal/stroy_material_parser/pkg/uniqueid"
)

type catalogRepository struct {
	db *sql.DB
}

func NewCatalogRepository(db *sql.DB) ports.ICatalogRepository {
	return &catalogRepository{db: db}
}

func (r *catalogRepository) qb() sq.StatementBuilderType {
	return sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
}

// SearchProducts uses ranked FTS + trigram fallback for typos. Cursor is a
// plain offset encoded as string: ranked search has no stable sort key, so
// classic id-cursor pagination doesn't apply; offsets are fine at this scale.
func (r *catalogRepository) SearchProducts(params catalog.SearchParams) (result []catalog.SearchItem, nextCursor string, err error) {
	offset := 0
	if params.Cursor != "" {
		if offset, err = strconv.Atoi(params.Cursor); err != nil || offset < 0 {
			return nil, "", errors.NewValidationError(err)
		}
	}

	q := r.qb().
		Select(
			"p.id", "p.store_id", "p.external_id", "p.raw_name", "p.norm_name",
			"p.attrs", "p.price", "p.unit", "p.in_stock", "p.quantity", "p.url",
			"p.category_path", "p.updated_at", "s.name", "s.slug",
		).
		From("catalog_module.products p").
		Join("catalog_module.stores s ON s.id = p.store_id").
		Where(sq.Expr(
			"(p.search_vector @@ plainto_tsquery('russian', ?) OR p.norm_name % ?)",
			params.Query, params.Query,
		))

	if params.InStockOnly {
		q = q.Where(sq.Eq{"p.in_stock": true})
	}
	if len(params.StoreSlugs) > 0 {
		q = q.Where(sq.Eq{"s.slug": params.StoreSlugs})
	}

	switch params.Sort {
	case catalog.SortPriceAsc:
		q = q.OrderBy("p.price ASC NULLS LAST")
	case catalog.SortPriceDesc:
		q = q.OrderBy("p.price DESC NULLS LAST")
	default: // relevance: in-stock first, then FTS rank, then trigram similarity
		q = q.OrderByClause(
			"p.in_stock DESC, ts_rank(p.search_vector, plainto_tsquery('russian', ?)) DESC, similarity(p.norm_name, ?) DESC",
			params.Query, params.Query,
		)
	}

	rows, err := q.Limit(uint64(params.Limit + 1)).Offset(uint64(offset)).RunWith(r.db).Query()
	if err != nil {
		return nil, "", dbutils.HandlePostgresError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			it        catalog.SearchItem
			attrsJSON []byte
			price     sql.NullFloat64
			quantity  sql.NullInt64
		)
		if err = rows.Scan(
			&it.ID, &it.StoreID, &it.ExternalID, &it.RawName, &it.NormName,
			&attrsJSON, &price, &it.Unit, &it.InStock, &quantity, &it.URL,
			&it.CategoryPath, &it.UpdatedAt, &it.StoreName, &it.StoreSlug,
		); err != nil {
			return nil, "", dbutils.HandlePostgresError(err)
		}
		if price.Valid {
			it.Price = &price.Float64
		}
		if quantity.Valid {
			q := int(quantity.Int64)
			it.Quantity = &q
		}
		if len(attrsJSON) > 0 {
			_ = json.Unmarshal(attrsJSON, &it.Attrs)
		}
		result = append(result, it)
	}
	if err = rows.Err(); err != nil {
		return nil, "", dbutils.HandlePostgresError(err)
	}

	if len(result) > params.Limit {
		result = result[:params.Limit]
		nextCursor = strconv.Itoa(offset + params.Limit)
	}
	return result, nextCursor, nil
}

func (r *catalogRepository) ListStores() (result []catalog.Store, err error) {
	rows, err := r.qb().
		Select(
			"s.id", "s.slug", "s.name", "s.site_url", "s.phone", "s.address",
			"s.hours", "s.prices_approximate", "s.scraped_at", "s.scrape_ok",
			"COUNT(p.id) AS product_count",
		).
		From("catalog_module.stores s").
		LeftJoin("catalog_module.products p ON p.store_id = s.id").
		GroupBy("s.id").
		OrderBy("s.name").
		RunWith(r.db).Query()
	if err != nil {
		return nil, dbutils.HandlePostgresError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			st        catalog.Store
			scrapedAt sql.NullTime
		)
		if err = rows.Scan(
			&st.ID, &st.Slug, &st.Name, &st.SiteURL, &st.Phone, &st.Address,
			&st.Hours, &st.PricesApproximate, &scrapedAt, &st.ScrapeOK, &st.ProductCount,
		); err != nil {
			return nil, dbutils.HandlePostgresError(err)
		}
		if scrapedAt.Valid {
			t := scrapedAt.Time
			st.ScrapedAt = &t
		}
		result = append(result, st)
	}
	return result, rows.Err()
}

func (r *catalogRepository) ReplaceStoreCatalog(ctx context.Context, storeSlug string, products []catalog.Product) (count int, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, dbutils.HandlePostgresError(err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// Serialize concurrent replaces of the SAME store (two overlapping
	// cron-scrape runs): the xact lock is released automatically on
	// commit/rollback, and different stores hash to different keys so they
	// still run in parallel.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", storeSlug); err != nil {
		return 0, dbutils.HandlePostgresError(err)
	}

	var storeID string
	err = r.qb().Select("id").From("catalog_module.stores").
		Where(sq.Eq{"slug": storeSlug}).
		RunWith(tx).QueryRowContext(ctx).Scan(&storeID)
	if err != nil {
		return 0, dbutils.HandlePostgresError(err)
	}

	if _, err = r.qb().Delete("catalog_module.products").
		Where(sq.Eq{"store_id": storeID}).
		RunWith(tx).ExecContext(ctx); err != nil {
		return 0, dbutils.HandlePostgresError(err)
	}

	now := time.Now()
	const batchSize = 500
	for start := 0; start < len(products); start += batchSize {
		end := min(start+batchSize, len(products))
		ins := r.qb().Insert("catalog_module.products").Columns(
			"id", "store_id", "external_id", "raw_name", "norm_name",
			"attrs", "price", "unit", "in_stock", "quantity", "url", "category_path",
			"created_at", "updated_at",
		)
		for _, p := range products[start:end] {
			id, idErr := uniqueid.GeneratePK("prd")
			if idErr != nil {
				err = idErr
				return 0, err
			}
			attrsJSON, _ := json.Marshal(p.Attrs)
			var price any
			if p.Price != nil {
				price = *p.Price
			}
			var quantity any
			if p.Quantity != nil {
				quantity = *p.Quantity
			}
			ins = ins.Values(
				id, storeID, p.ExternalID, p.RawName, p.NormName,
				attrsJSON, price, p.Unit, p.InStock, quantity, p.URL, p.CategoryPath,
				now, now,
			)
		}
		if _, err = ins.RunWith(tx).ExecContext(ctx); err != nil {
			return 0, dbutils.HandlePostgresError(err)
		}
	}

	if _, err = r.qb().Update("catalog_module.stores").
		Set("scraped_at", now).
		Set("scrape_ok", true).
		Set("updated_at", now).
		Where(sq.Eq{"id": storeID}).
		RunWith(tx).ExecContext(ctx); err != nil {
		return 0, dbutils.HandlePostgresError(err)
	}

	if err = tx.Commit(); err != nil {
		return 0, dbutils.HandlePostgresError(err)
	}
	return len(products), nil
}

func (r *catalogRepository) StoreProductCount(ctx context.Context, storeSlug string) (count int, err error) {
	err = r.qb().
		Select("COUNT(p.id)").
		From("catalog_module.stores s").
		LeftJoin("catalog_module.products p ON p.store_id = s.id").
		Where(sq.Eq{"s.slug": storeSlug}).
		GroupBy("s.id").
		RunWith(r.db).QueryRowContext(ctx).Scan(&count)
	if err == sql.ErrNoRows {
		return 0, nil // unknown store — treat as "no previous data"
	}
	return count, dbutils.HandlePostgresError(err)
}

func (r *catalogRepository) MarkScrapeFailed(ctx context.Context, storeSlug string) (err error) {
	_, err = r.qb().Update("catalog_module.stores").
		Set("scrape_ok", false).
		Set("updated_at", time.Now()).
		Where(sq.Eq{"slug": storeSlug}).
		RunWith(r.db).ExecContext(ctx)
	return dbutils.HandlePostgresError(err)
}

func (r *catalogRepository) InsertSearchLog(query string, results int) (err error) {
	id, err := uniqueid.GeneratePK("slog")
	if err != nil {
		return err
	}
	_, err = r.qb().Insert("catalog_module.search_log").
		Columns("id", "query", "results", "created_at").
		Values(id, query, results, time.Now()).
		RunWith(r.db).Exec()
	return dbutils.HandlePostgresError(err)
}

func (r *catalogRepository) InsertClickLog(p catalog.ClickParams) (err error) {
	id, err := uniqueid.GeneratePK("clk")
	if err != nil {
		return err
	}
	_, err = r.qb().Insert("catalog_module.click_log").
		Columns("id", "query", "store_slug", "product_name", "url", "created_at").
		Values(id, p.Query, p.StoreSlug, p.ProductName, p.URL, time.Now()).
		RunWith(r.db).Exec()
	return dbutils.HandlePostgresError(err)
}
