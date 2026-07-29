-- Exact stock amount from the source (bitrix stepper data-max); NULL = unknown.
ALTER TABLE catalog_module.products ADD COLUMN quantity INT;
