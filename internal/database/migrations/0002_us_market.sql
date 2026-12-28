-- Structured addresses, business identifiers and named sales taxes.
-- Existing records keep their content and their printed appearance.

-- New installations use US defaults. Workspaces that rely on an earlier
-- default keep it.
INSERT OR IGNORE INTO settings SELECT id, 'paper', '"A4"' FROM owners;
INSERT OR IGNORE INTO settings SELECT id, 'dateFormat', '"medium"' FROM owners;
INSERT OR IGNORE INTO settings SELECT id, 'taxLabel', '"Tax"' FROM owners;

ALTER TABLE business_profiles ADD COLUMN dba TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN sales_tax_id TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN line1 TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN line2 TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN city TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN state TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN postal_code TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN country TEXT NOT NULL DEFAULT '';
ALTER TABLE business_profiles ADD COLUMN show_legal_name INTEGER NOT NULL DEFAULT 1 CHECK (show_legal_name IN (0,1));
ALTER TABLE business_profiles ADD COLUMN show_dba INTEGER NOT NULL DEFAULT 1 CHECK (show_dba IN (0,1));
ALTER TABLE business_profiles ADD COLUMN show_tax_id INTEGER NOT NULL DEFAULT 0 CHECK (show_tax_id IN (0,1));
ALTER TABLE business_profiles ADD COLUMN show_sales_tax_id INTEGER NOT NULL DEFAULT 0 CHECK (show_sales_tax_id IN (0,1));
UPDATE business_profiles SET line1 = replace(replace(address, char(13), ''), char(10), ', '), show_tax_id = (tax_id <> '');
ALTER TABLE business_profiles DROP COLUMN address;

ALTER TABLE client_addresses ADD COLUMN line1 TEXT NOT NULL DEFAULT '';
ALTER TABLE client_addresses ADD COLUMN line2 TEXT NOT NULL DEFAULT '';
ALTER TABLE client_addresses ADD COLUMN city TEXT NOT NULL DEFAULT '';
ALTER TABLE client_addresses ADD COLUMN state TEXT NOT NULL DEFAULT '';
ALTER TABLE client_addresses ADD COLUMN postal_code TEXT NOT NULL DEFAULT '';
ALTER TABLE client_addresses ADD COLUMN country TEXT NOT NULL DEFAULT '';
UPDATE client_addresses SET line1 = replace(replace(address, char(13), ''), char(10), ', ');
INSERT INTO client_addresses (client_id, kind, address)
  SELECT id, 'billing', '' FROM clients c WHERE country <> '' AND NOT EXISTS (SELECT 1 FROM client_addresses WHERE client_id = c.id AND kind = 'billing');
UPDATE client_addresses SET country = (SELECT country FROM clients WHERE id = client_id) WHERE kind = 'billing';
ALTER TABLE client_addresses DROP COLUMN address;
ALTER TABLE clients DROP COLUMN country;

ALTER TABLE clients ADD COLUMN show_tax_ids INTEGER NOT NULL DEFAULT 0 CHECK (show_tax_ids IN (0,1));
ALTER TABLE clients ADD COLUMN tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (tax_exempt IN (0,1));
ALTER TABLE clients ADD COLUMN exemption TEXT NOT NULL DEFAULT '';
UPDATE clients SET show_tax_ids = (tax_id <> '' OR vat <> '');

-- An empty tax name marks a non-taxable line, catalog item or shipping charge.
ALTER TABLE catalog_items ADD COLUMN tax_name TEXT NOT NULL DEFAULT '';
UPDATE catalog_items SET tax_name = 'Tax' WHERE tax_micro > 0;
ALTER TABLE quote_items ADD COLUMN tax_name TEXT NOT NULL DEFAULT 'Tax';
ALTER TABLE invoice_items ADD COLUMN tax_name TEXT NOT NULL DEFAULT 'Tax';
ALTER TABLE credit_note_items ADD COLUMN tax_name TEXT NOT NULL DEFAULT 'Tax';

ALTER TABLE quotes ADD COLUMN tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (tax_exempt IN (0,1));
ALTER TABLE quotes ADD COLUMN shipping_tax_name TEXT NOT NULL DEFAULT '';
ALTER TABLE quotes ADD COLUMN shipping_tax_micro INTEGER NOT NULL DEFAULT 0 CHECK (shipping_tax_micro BETWEEN 0 AND 100000000);
ALTER TABLE quotes ADD COLUMN shipping_tax INTEGER NOT NULL DEFAULT 0 CHECK (shipping_tax >= 0);
ALTER TABLE invoices ADD COLUMN tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (tax_exempt IN (0,1));
ALTER TABLE invoices ADD COLUMN shipping_tax_name TEXT NOT NULL DEFAULT '';
ALTER TABLE invoices ADD COLUMN shipping_tax_micro INTEGER NOT NULL DEFAULT 0 CHECK (shipping_tax_micro BETWEEN 0 AND 100000000);
ALTER TABLE invoices ADD COLUMN shipping_tax INTEGER NOT NULL DEFAULT 0 CHECK (shipping_tax >= 0);
ALTER TABLE credit_notes ADD COLUMN tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (tax_exempt IN (0,1));
ALTER TABLE credit_notes ADD COLUMN shipping_tax_name TEXT NOT NULL DEFAULT '';
ALTER TABLE credit_notes ADD COLUMN shipping_tax_micro INTEGER NOT NULL DEFAULT 0 CHECK (shipping_tax_micro BETWEEN 0 AND 100000000);
ALTER TABLE credit_notes ADD COLUMN shipping_tax INTEGER NOT NULL DEFAULT 0 CHECK (shipping_tax >= 0);

-- The new amounts are as final as the others. Credit notes are already locked.
CREATE TRIGGER invoices_tax_locked BEFORE UPDATE ON invoices WHEN OLD.state <> 'draft' AND (
  NEW.tax_exempt IS NOT OLD.tax_exempt OR NEW.shipping_tax_name IS NOT OLD.shipping_tax_name
  OR NEW.shipping_tax_micro IS NOT OLD.shipping_tax_micro OR NEW.shipping_tax IS NOT OLD.shipping_tax)
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER quotes_tax_locked BEFORE UPDATE ON quotes WHEN OLD.state <> 'draft' AND (
  NEW.tax_exempt IS NOT OLD.tax_exempt OR NEW.shipping_tax_name IS NOT OLD.shipping_tax_name
  OR NEW.shipping_tax_micro IS NOT OLD.shipping_tax_micro OR NEW.shipping_tax IS NOT OLD.shipping_tax)
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
