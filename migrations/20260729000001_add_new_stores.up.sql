-- Новые источники, найденные 2026-07-29: Галерея напольных покрытий (OpenCart)
-- и Сантехника & Отопление (Megagroup CMS.S3). Данные — со страниц контактов
-- самих магазинов.
INSERT INTO catalog_module.stores (id, slug, name, site_url, phone, prices_approximate, address) VALUES
    ('st_galereya', 'galereya', 'Галерея напольных покрытий', 'https://якутия.галереяпола.рф', '8-800-201-54-02',    FALSE, 'г. Якутск, ул. Можайского, 62/3, ТК «СЛТК»'),
    ('st_santot',   'santot',   'Сантехника & Отопление',     'https://sant-ot.ru',            '+7 (924) 660-16-80', FALSE, 'г. Якутск, ул. Петра Алексеева, 62Б; ул. Жорницкого, 33/2 (ТВЦ «Строительный», пав. 21); ул. Жорницкого, 35 (ТВЦ «Строительный», 2 эт., пав. 231)')
ON CONFLICT (slug) DO NOTHING;

-- СтройСити переехал: старый Tilda-домен stroycity-ykt.ru отвязан (404),
-- актуальный сайт stroysiti-ykt.ru; контакты — со страницы /contacts/.
UPDATE catalog_module.stores
SET site_url = 'https://stroysiti-ykt.ru',
    phone    = '+7 914 272 63 33',
    address  = 'г. Якутск, ул. Жорницкого, 9 к4'
WHERE slug = 'stroycity';
