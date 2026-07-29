INSERT INTO catalog_module.stores (id, slug, name, site_url, phone, prices_approximate, address) VALUES
    ('st_sbiznes', 'sbiznes', 'Сибирский Бизнес', 'https://ykt.sbiznes.ru', '+7 (4112) 32-28-38', TRUE, 'Якутск, Хатынг-Юряхское шоссе 5 км, 14 (склад №1); ул. 50 лет Советской Армии, 61/1 (склад №2)')
ON CONFLICT (slug) DO NOTHING;
