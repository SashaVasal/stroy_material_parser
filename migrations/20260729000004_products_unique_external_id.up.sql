-- Guard against duplicate rows for the same source product if two scrape runs
-- ever overlap (a run is now also serialized by a per-store advisory lock).
-- Partial: many sources leave external_id empty ('') — those are excluded so
-- they don't all collide on one key.
CREATE UNIQUE INDEX IF NOT EXISTS idx_products_store_external_id
    ON catalog_module.products (store_id, external_id)
    WHERE external_id <> '';
