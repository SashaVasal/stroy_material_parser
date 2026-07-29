-- sbiznes — единственный магазин без рабочего источника: региональный
-- каталог ykt.sbiznes.ru пуст (no_goods, проверено 2026-07-26), парсер не
-- подключался. Товары удаляются каскадом.
DELETE FROM catalog_module.stores WHERE slug = 'sbiznes';
