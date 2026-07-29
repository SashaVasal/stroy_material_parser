-- Physical pickup addresses in Yakutsk (verbatim from the store sites,
-- collected 2026-07-26). Semicolon-separated when a store has several points.
ALTER TABLE catalog_module.stores ADD COLUMN address TEXT NOT NULL DEFAULT '';

UPDATE catalog_module.stores SET address = 'г. Якутск, пр. им. Михаила Николаева, 1; ул. 50 лет Советской Армии, 53/1' WHERE slug = 'metalltorg';
UPDATE catalog_module.stores SET address = 'Якутск, Вилюйский тракт 3 км, 1/4; Автострада 50 лет Октября, 1Б; Бестужева-Марлинского, 64/1' WHERE slug = 'unicom';
UPDATE catalog_module.stores SET address = 'Якутск, Вилюйский тракт 3 км, 1/4; Автострада 50 лет Октября, 1Б; Бестужева-Марлинского, 64/1', phone = '+7 (4112) 455-111' WHERE slug = 'planeta';
UPDATE catalog_module.stores SET address = 'г. Якутск, проспект Михаила Николаева, 25/5 (Магазин №1); ул. Жорницкого, 33, 3 этаж, пав. 50 (Магазин №3)', phone = '+7 (4112) 355-367' WHERE slug = 'vtt';
UPDATE catalog_module.stores SET address = 'г. Якутск, Покровский тракт, 1 стр. Г (ТК «Тройка ДВ», пункт выдачи)' WHERE slug = 'skladremonta';
UPDATE catalog_module.stores SET address = 'Якутск, Хатынг-Юряхское шоссе 5 км, 14 (склад №1); ул. 50 лет Советской Армии, 61/1 (склад №2)' WHERE slug = 'sbiznes';
UPDATE catalog_module.stores SET address = 'г. Якутск, ул. Петра Алексеева, д. 12/1', phone = '+7 (914) 270-68-70' WHERE slug = 'elektrosnab';
-- stroycity: сайт (Tilda) не опубликован, адреса нет
