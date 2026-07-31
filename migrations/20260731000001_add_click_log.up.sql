-- Аналитика кликов: какие товары/магазины открывали из выдачи и по какому
-- запросу. Поисковые запросы уже пишутся в catalog_module.search_log.
CREATE TABLE IF NOT EXISTS catalog_module.click_log (
    id VARCHAR(255) PRIMARY KEY,
    query TEXT NOT NULL DEFAULT '',
    store_slug VARCHAR(100) NOT NULL DEFAULT '',
    product_name TEXT NOT NULL DEFAULT '',
    url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_click_log_created_at ON catalog_module.click_log(created_at);
CREATE INDEX idx_click_log_store ON catalog_module.click_log(store_slug);
