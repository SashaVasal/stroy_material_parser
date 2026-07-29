DELETE FROM catalog_module.stores WHERE slug IN ('galereya', 'santot');

UPDATE catalog_module.stores
SET site_url = 'https://stroycity-ykt.ru',
    phone    = '',
    address  = ''
WHERE slug = 'stroycity';
