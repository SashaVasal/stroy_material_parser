-- Новые источники, найденные 2026-07-30: «Синборд» (= ООО «СибНорд», Bitrix),
-- «Интехстрой» (ЗАО, its96.ru, Django REST API) и «Космос» (ООО «Современный
-- дом», Tilda Store). Адреса — со страниц контактов/справочников; часы пока
-- не заполнены. Товары наполнит ближайший прогон скрейпера.
INSERT INTO catalog_module.stores (id, slug, name, site_url, phone, prices_approximate, address) VALUES
    ('st_sibnord',    'sibnord',    'СибНорд',     'https://sibnord.ru',   '', FALSE, 'г. Якутск, ул. Челюскина, 37/7'),
    ('st_intehstroy', 'intehstroy', 'Интехстрой',  'https://www.its96.ru', '', FALSE, 'г. Якутск, ул. Леваневского, 3'),
    ('st_kosmos',     'kosmos',     'Космос',      'https://kosmos-ykt.ru','', FALSE, 'г. Якутск, ул. Космонавтов, 23')
ON CONFLICT (slug) DO NOTHING;
