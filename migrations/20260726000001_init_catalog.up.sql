CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE SCHEMA IF NOT EXISTS catalog_module;

CREATE TABLE IF NOT EXISTS catalog_module.stores (
    id VARCHAR(255) PRIMARY KEY,
    slug VARCHAR(100) NOT NULL UNIQUE,
    name TEXT NOT NULL,
    site_url TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    prices_approximate BOOLEAN NOT NULL DEFAULT FALSE,
    scraped_at TIMESTAMP,
    scrape_ok BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS catalog_module.products (
    id VARCHAR(255) PRIMARY KEY,
    store_id VARCHAR(255) NOT NULL REFERENCES catalog_module.stores(id) ON DELETE CASCADE,
    external_id TEXT NOT NULL DEFAULT '',
    raw_name TEXT NOT NULL,
    norm_name TEXT NOT NULL,
    attrs JSONB NOT NULL DEFAULT '{}',
    price DECIMAL(19, 4),
    unit VARCHAR(50) NOT NULL DEFAULT '',
    in_stock BOOLEAN NOT NULL DEFAULT FALSE,
    url TEXT NOT NULL DEFAULT '',
    category_path TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    search_vector tsvector GENERATED ALWAYS AS (to_tsvector('russian', norm_name)) STORED
);

CREATE INDEX idx_products_store_id ON catalog_module.products(store_id);
CREATE INDEX idx_products_in_stock ON catalog_module.products(in_stock);
CREATE INDEX idx_products_fts ON catalog_module.products USING gin(search_vector);
CREATE INDEX idx_products_trgm ON catalog_module.products USING gin(norm_name gin_trgm_ops);
CREATE INDEX idx_products_attrs ON catalog_module.products USING gin(attrs);

CREATE TABLE IF NOT EXISTS catalog_module.search_log (
    id VARCHAR(255) PRIMARY KEY,
    query TEXT NOT NULL,
    results INT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_search_log_created_at ON catalog_module.search_log(created_at);

-- Seed: источники из ТЗ. Фиксированные читаемые id — это справочник, не пользовательские данные.
INSERT INTO catalog_module.stores (id, slug, name, site_url, phone, prices_approximate) VALUES
    ('st_metalltorg',   'metalltorg',    'Металл Торг',        'https://metalltorg.biz',            '+7 (4112) 47-33-33', FALSE),
    ('st_unicom',       'unicom',        'Юником',             'https://unicom-ykt.ru',             '+7 (4112) 455-000',  FALSE),
    ('st_planeta',      'planeta',       'Планета Электро',    'https://planeta-electro.com',       '',                   FALSE),
    ('st_vtt',          'vtt',           'Востоктехторг',      'https://vtt14.ru',                  '',                   FALSE),
    ('st_skladremonta', 'skladremonta',  'Склад Ремонта',      'https://yakutia.skladremonta.ru',   '8-800-775-27-27',    FALSE),
    ('st_sbiznes',      'sbiznes',       'Сибирский Бизнес',   'https://ykt.sbiznes.ru',            '+7 (4112) 32-28-38', TRUE),
    ('st_stroycity',    'stroycity',     'СтройСити',          'https://stroycity-ykt.ru',          '',                   FALSE),
    ('st_elektrosnab',  'elektrosnab',   'Электроснаб-Якутск', 'https://электроснаб-якутск.рф',     '',                   FALSE)
ON CONFLICT (slug) DO NOTHING;
