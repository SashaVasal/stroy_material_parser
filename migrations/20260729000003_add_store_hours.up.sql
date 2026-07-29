-- Часы работы (verbatim с сайтов магазинов / 2ГИС / Яндекс.Карт,
-- собраны 2026-07-29). Для магазинов с несколькими точками график
-- привязан к адресу через точку с запятой.
ALTER TABLE catalog_module.stores ADD COLUMN hours TEXT NOT NULL DEFAULT '';

UPDATE catalog_module.stores SET hours = 'пр. Михаила Николаева, 1: Пн–Пт 9:00–20:00, Сб–Вс 10:00–18:00; ул. 50 лет Советской Армии, 53/1: Пн–Пт 9:00–18:00, Сб 10:00–16:00, Вс — выходной' WHERE slug = 'metalltorg';
UPDATE catalog_module.stores SET hours = 'Пн–Пт 9:00–19:00, Сб–Вс 10:00–19:00' WHERE slug = 'unicom';
UPDATE catalog_module.stores SET hours = 'Пн–Пт 9:00–19:00, Сб–Вс 10:00–19:00' WHERE slug = 'planeta';
UPDATE catalog_module.stores SET hours = 'Магазин №1 (Михаила Николаева, 25/5): Пн–Пт 9:00–18:00, Сб–Вс 9:00–17:00; Магазин №3 (Жорницкого, 33, пав. 50): Пн–Вс 10:00–18:00' WHERE slug = 'vtt';
UPDATE catalog_module.stores SET hours = 'Пн–Вс 10:00–18:00' WHERE slug = 'elektrosnab';
UPDATE catalog_module.stores SET hours = 'Пн–Сб 9:00–18:00, Вс — выходной' WHERE slug = 'stroycity';
UPDATE catalog_module.stores SET hours = 'Пн–Пт 12:00–20:00, Сб–Вс — выходной' WHERE slug = 'galereya';
UPDATE catalog_module.stores SET hours = 'Ежедневно 10:00–19:00' WHERE slug = 'santot';
-- skladremonta: часы пункта выдачи нигде не опубликованы (проверены сайт,
-- 2ГИС, Яндекс.Карты); выдача идёт с терминала ТК «Тройка ДВ».
