-- Conventions
--   *_micro   decimal inputs scaled by 1,000,000
--   amounts   integers in currency minor units
--   dates     YYYY-MM-DD, timestamps RFC 3339 in UTC

CREATE TABLE owners (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  created_at TEXT NOT NULL
) STRICT;

CREATE TABLE assets (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  sha256 TEXT NOT NULL,
  mime TEXT NOT NULL CHECK (mime IN ('image/png','image/jpeg','image/webp')),
  width INTEGER NOT NULL CHECK (width > 0),
  height INTEGER NOT NULL CHECK (height > 0),
  data BLOB NOT NULL CHECK (length(data) <= 400000),
  created_at TEXT NOT NULL,
  UNIQUE (owner_id, sha256)
) STRICT;

CREATE TABLE business_profiles (
  owner_id TEXT PRIMARY KEY REFERENCES owners(id),
  name TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  website TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '',
  return_address TEXT NOT NULL DEFAULT '',
  tax_id TEXT NOT NULL DEFAULT '',
  logo_id TEXT REFERENCES assets(id),
  updated_at TEXT NOT NULL
) STRICT;

CREATE TABLE settings (
  owner_id TEXT NOT NULL REFERENCES owners(id),
  key TEXT NOT NULL,
  value TEXT NOT NULL CHECK (json_valid(value)),
  PRIMARY KEY (owner_id, key)
) STRICT, WITHOUT ROWID;

CREATE TABLE tax_rates (
  owner_id TEXT NOT NULL REFERENCES owners(id),
  position INTEGER NOT NULL,
  name TEXT NOT NULL CHECK (name <> ''),
  rate_micro INTEGER NOT NULL CHECK (rate_micro BETWEEN 0 AND 100000000),
  PRIMARY KEY (owner_id, position)
) STRICT;

CREATE TABLE payment_methods (
  owner_id TEXT NOT NULL REFERENCES owners(id),
  position INTEGER NOT NULL,
  name TEXT NOT NULL CHECK (name <> ''),
  PRIMARY KEY (owner_id, position),
  UNIQUE (owner_id, name)
) STRICT;

CREATE TABLE document_sequences (
  owner_id TEXT NOT NULL REFERENCES owners(id),
  kind TEXT NOT NULL CHECK (kind IN ('invoices','quotes','receipts','credits')),
  prefix TEXT NOT NULL CHECK (prefix <> ''),
  next INTEGER NOT NULL CHECK (next > 0),
  PRIMARY KEY (owner_id, kind)
) STRICT;

CREATE TABLE clients (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  type TEXT NOT NULL CHECK (type IN ('company','individual')),
  name TEXT NOT NULL CHECK (name <> ''),
  company TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  phone TEXT NOT NULL DEFAULT '',
  website TEXT NOT NULL DEFAULT '',
  country TEXT NOT NULL DEFAULT '',
  tax_id TEXT NOT NULL DEFAULT '',
  vat TEXT NOT NULL DEFAULT '',
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  terms INTEGER NOT NULL CHECK (terms BETWEEN 0 AND 365),
  notes TEXT NOT NULL DEFAULT '',
  archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0,1)),
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (type = 'individual' OR company <> '')
) STRICT;
CREATE INDEX clients_owner ON clients(owner_id, archived);

CREATE TABLE client_addresses (
  client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('billing','shipping')),
  address TEXT NOT NULL,
  PRIMARY KEY (client_id, kind)
) STRICT;

-- Products and services share one catalog and differ by type.
CREATE TABLE catalog_items (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  type TEXT NOT NULL CHECK (type IN ('product','service')),
  name TEXT NOT NULL CHECK (name <> ''),
  sku TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  unit TEXT NOT NULL CHECK (unit <> ''),
  price_micro INTEGER NOT NULL CHECK (price_micro >= 0),
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  tax_micro INTEGER NOT NULL CHECK (tax_micro BETWEEN 0 AND 100000000),
  archived INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0,1)),
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX catalog_sku ON catalog_items(owner_id, sku COLLATE NOCASE) WHERE sku <> '';

CREATE TABLE quotes (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  number TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL CHECK (state IN ('draft','issued','accepted','rejected','converted')),
  client_id TEXT NOT NULL REFERENCES clients(id),
  issue_date TEXT NOT NULL CHECK (issue_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  due_date TEXT NOT NULL,
  terms INTEGER NOT NULL CHECK (terms BETWEEN 0 AND 365),
  po TEXT NOT NULL DEFAULT '',
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  template TEXT NOT NULL,
  paper TEXT NOT NULL CHECK (paper IN ('A4','Letter')),
  accent TEXT NOT NULL,
  tax_mode TEXT NOT NULL CHECK (tax_mode IN ('exclusive','inclusive')),
  shipping_micro INTEGER NOT NULL CHECK (shipping_micro >= 0),
  notes TEXT NOT NULL DEFAULT '',
  conditions TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  bank TEXT NOT NULL DEFAULT '',
  logo_id TEXT REFERENCES assets(id),
  business_json TEXT NOT NULL DEFAULT '',
  client_json TEXT NOT NULL DEFAULT '',
  subtotal INTEGER NOT NULL CHECK (subtotal >= 0),
  discount INTEGER NOT NULL CHECK (discount >= 0),
  tax INTEGER NOT NULL CHECK (tax >= 0),
  shipping INTEGER NOT NULL CHECK (shipping >= 0),
  total INTEGER NOT NULL CHECK (total >= 0),
  issued_at TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (due_date >= issue_date),
  CHECK (state = 'draft' OR (number <> '' AND business_json <> '' AND client_json <> '' AND total > 0))
) STRICT;

CREATE TABLE invoices (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  number TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL CHECK (state IN ('draft','issued','sent','void')),
  client_id TEXT NOT NULL REFERENCES clients(id),
  source_quote_id TEXT UNIQUE REFERENCES quotes(id),
  issue_date TEXT NOT NULL CHECK (issue_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  due_date TEXT NOT NULL,
  terms INTEGER NOT NULL CHECK (terms BETWEEN 0 AND 365),
  po TEXT NOT NULL DEFAULT '',
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  template TEXT NOT NULL,
  paper TEXT NOT NULL CHECK (paper IN ('A4','Letter')),
  accent TEXT NOT NULL,
  tax_mode TEXT NOT NULL CHECK (tax_mode IN ('exclusive','inclusive')),
  shipping_micro INTEGER NOT NULL CHECK (shipping_micro >= 0),
  notes TEXT NOT NULL DEFAULT '',
  conditions TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  bank TEXT NOT NULL DEFAULT '',
  logo_id TEXT REFERENCES assets(id),
  business_json TEXT NOT NULL DEFAULT '',
  client_json TEXT NOT NULL DEFAULT '',
  subtotal INTEGER NOT NULL CHECK (subtotal >= 0),
  discount INTEGER NOT NULL CHECK (discount >= 0),
  tax INTEGER NOT NULL CHECK (tax >= 0),
  shipping INTEGER NOT NULL CHECK (shipping >= 0),
  total INTEGER NOT NULL CHECK (total >= 0),
  issued_at TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (due_date >= issue_date),
  CHECK (state = 'draft' OR (number <> '' AND business_json <> '' AND client_json <> '' AND total > 0))
) STRICT;

CREATE TABLE credit_notes (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  number TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL CHECK (state IN ('draft','issued')),
  client_id TEXT NOT NULL REFERENCES clients(id),
  invoice_id TEXT NOT NULL REFERENCES invoices(id),
  issue_date TEXT NOT NULL CHECK (issue_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
  po TEXT NOT NULL DEFAULT '',
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  template TEXT NOT NULL,
  paper TEXT NOT NULL CHECK (paper IN ('A4','Letter')),
  accent TEXT NOT NULL,
  tax_mode TEXT NOT NULL CHECK (tax_mode IN ('exclusive','inclusive')),
  shipping_micro INTEGER NOT NULL CHECK (shipping_micro >= 0),
  notes TEXT NOT NULL DEFAULT '',
  conditions TEXT NOT NULL DEFAULT '',
  instructions TEXT NOT NULL DEFAULT '',
  bank TEXT NOT NULL DEFAULT '',
  logo_id TEXT REFERENCES assets(id),
  business_json TEXT NOT NULL DEFAULT '',
  client_json TEXT NOT NULL DEFAULT '',
  subtotal INTEGER NOT NULL CHECK (subtotal >= 0),
  discount INTEGER NOT NULL CHECK (discount >= 0),
  tax INTEGER NOT NULL CHECK (tax >= 0),
  shipping INTEGER NOT NULL CHECK (shipping >= 0),
  total INTEGER NOT NULL CHECK (total >= 0),
  issued_at TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (state = 'draft' OR (number <> '' AND business_json <> '' AND client_json <> '' AND total > 0))
) STRICT;

CREATE UNIQUE INDEX quotes_number ON quotes(owner_id, number COLLATE NOCASE) WHERE number <> '';
CREATE UNIQUE INDEX invoices_number ON invoices(owner_id, number COLLATE NOCASE) WHERE number <> '';
CREATE UNIQUE INDEX credit_notes_number ON credit_notes(owner_id, number COLLATE NOCASE) WHERE number <> '';
CREATE INDEX quotes_client ON quotes(client_id);
CREATE INDEX invoices_client ON invoices(client_id);
CREATE INDEX invoices_report ON invoices(owner_id, currency, issue_date);
CREATE INDEX credit_notes_invoice ON credit_notes(invoice_id);
CREATE INDEX credit_notes_client ON credit_notes(client_id);

CREATE TABLE quote_items (
  document_id TEXT NOT NULL REFERENCES quotes(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  product_id TEXT REFERENCES catalog_items(id),
  product_name TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL CHECK (description <> ''),
  quantity_micro INTEGER NOT NULL CHECK (quantity_micro > 0),
  unit TEXT NOT NULL DEFAULT '',
  price_micro INTEGER NOT NULL CHECK (price_micro >= 0),
  discount_kind TEXT NOT NULL CHECK (discount_kind IN ('percent','fixed')),
  discount_micro INTEGER NOT NULL CHECK (discount_micro >= 0),
  tax_micro INTEGER NOT NULL CHECK (tax_micro BETWEEN 0 AND 100000000),
  gross INTEGER NOT NULL CHECK (gross >= 0),
  discount INTEGER NOT NULL CHECK (discount BETWEEN 0 AND gross),
  net INTEGER NOT NULL CHECK (net >= 0),
  tax INTEGER NOT NULL CHECK (tax >= 0),
  total INTEGER NOT NULL CHECK (total = net + tax),
  PRIMARY KEY (document_id, position)
) STRICT;

CREATE TABLE invoice_items (
  document_id TEXT NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  product_id TEXT REFERENCES catalog_items(id),
  product_name TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL CHECK (description <> ''),
  quantity_micro INTEGER NOT NULL CHECK (quantity_micro > 0),
  unit TEXT NOT NULL DEFAULT '',
  price_micro INTEGER NOT NULL CHECK (price_micro >= 0),
  discount_kind TEXT NOT NULL CHECK (discount_kind IN ('percent','fixed')),
  discount_micro INTEGER NOT NULL CHECK (discount_micro >= 0),
  tax_micro INTEGER NOT NULL CHECK (tax_micro BETWEEN 0 AND 100000000),
  gross INTEGER NOT NULL CHECK (gross >= 0),
  discount INTEGER NOT NULL CHECK (discount BETWEEN 0 AND gross),
  net INTEGER NOT NULL CHECK (net >= 0),
  tax INTEGER NOT NULL CHECK (tax >= 0),
  total INTEGER NOT NULL CHECK (total = net + tax),
  PRIMARY KEY (document_id, position)
) STRICT;

CREATE TABLE credit_note_items (
  document_id TEXT NOT NULL REFERENCES credit_notes(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  product_id TEXT REFERENCES catalog_items(id),
  product_name TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL CHECK (description <> ''),
  quantity_micro INTEGER NOT NULL CHECK (quantity_micro > 0),
  unit TEXT NOT NULL DEFAULT '',
  price_micro INTEGER NOT NULL CHECK (price_micro >= 0),
  discount_kind TEXT NOT NULL CHECK (discount_kind IN ('percent','fixed')),
  discount_micro INTEGER NOT NULL CHECK (discount_micro >= 0),
  tax_micro INTEGER NOT NULL CHECK (tax_micro BETWEEN 0 AND 100000000),
  gross INTEGER NOT NULL CHECK (gross >= 0),
  discount INTEGER NOT NULL CHECK (discount BETWEEN 0 AND gross),
  net INTEGER NOT NULL CHECK (net >= 0),
  tax INTEGER NOT NULL CHECK (tax >= 0),
  total INTEGER NOT NULL CHECK (total = net + tax),
  PRIMARY KEY (document_id, position)
) STRICT;

CREATE TABLE payments (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  invoice_id TEXT NOT NULL REFERENCES invoices(id),
  client_id TEXT NOT NULL REFERENCES clients(id),
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  amount INTEGER NOT NULL CHECK (amount > 0),
  paid_on TEXT NOT NULL,
  method TEXT NOT NULL CHECK (method <> ''),
  reference TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  reversed_at TEXT NOT NULL DEFAULT '',
  reversal_reason TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  CHECK (reversed_at = '' OR reversal_reason <> '')
) STRICT;
CREATE INDEX payments_invoice ON payments(invoice_id);
CREATE INDEX payments_client ON payments(client_id);
CREATE INDEX payments_report ON payments(owner_id, currency, paid_on);

CREATE TABLE receipts (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  number TEXT NOT NULL CHECK (number <> ''),
  state TEXT NOT NULL CHECK (state IN ('issued','void')),
  payment_id TEXT NOT NULL REFERENCES payments(id),
  invoice_id TEXT NOT NULL REFERENCES invoices(id),
  client_id TEXT NOT NULL REFERENCES clients(id),
  receipt_date TEXT NOT NULL,
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  amount INTEGER NOT NULL CHECK (amount > 0),
  method TEXT NOT NULL,
  reference TEXT NOT NULL DEFAULT '',
  template TEXT NOT NULL,
  paper TEXT NOT NULL CHECK (paper IN ('A4','Letter')),
  accent TEXT NOT NULL,
  notes TEXT NOT NULL DEFAULT '',
  business_json TEXT NOT NULL CHECK (business_json <> ''),
  client_json TEXT NOT NULL CHECK (client_json <> ''),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX receipts_number ON receipts(owner_id, number COLLATE NOCASE);
CREATE UNIQUE INDEX receipts_payment ON receipts(payment_id) WHERE state = 'issued';

CREATE TABLE expense_categories (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  name TEXT NOT NULL CHECK (name <> ''),
  position INTEGER NOT NULL,
  UNIQUE (owner_id, name)
) STRICT;

CREATE TABLE expenses (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  category_id TEXT NOT NULL REFERENCES expense_categories(id),
  vendor TEXT NOT NULL CHECK (vendor <> ''),
  spent_on TEXT NOT NULL,
  currency TEXT NOT NULL CHECK (length(currency) = 3),
  amount INTEGER NOT NULL CHECK (amount > 0),
  tax INTEGER NOT NULL CHECK (tax BETWEEN 0 AND amount),
  notes TEXT NOT NULL DEFAULT '',
  version INTEGER NOT NULL DEFAULT 1,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
) STRICT;
CREATE INDEX expenses_report ON expenses(owner_id, currency, spent_on);

CREATE TABLE activity (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  at TEXT NOT NULL,
  channel TEXT NOT NULL CHECK (channel IN ('web','mcp','cli','system')),
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL DEFAULT '',
  entity_id TEXT NOT NULL DEFAULT '',
  client_id TEXT REFERENCES clients(id),
  label TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX activity_client ON activity(client_id, id);
CREATE INDEX activity_channel ON activity(owner_id, channel, id);

CREATE TABLE mcp_permissions (
  owner_id TEXT PRIMARY KEY REFERENCES owners(id),
  enabled INTEGER NOT NULL DEFAULT 0 CHECK (enabled IN (0,1)),
  allow_read INTEGER NOT NULL DEFAULT 1 CHECK (allow_read IN (0,1)),
  allow_write INTEGER NOT NULL DEFAULT 0 CHECK (allow_write IN (0,1)),
  confirm_writes INTEGER NOT NULL DEFAULT 1 CHECK (confirm_writes IN (0,1))
) STRICT;

-- Changes requested by an AI client that wait for approval in the application.
CREATE TABLE mcp_requests (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  tool TEXT NOT NULL,
  arguments TEXT NOT NULL CHECK (json_valid(arguments)),
  summary TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('pending','approved','rejected')),
  result_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  decided_at TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE backups (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL REFERENCES owners(id),
  file_name TEXT NOT NULL UNIQUE,
  kind TEXT NOT NULL CHECK (kind IN ('manual','automatic','safety')),
  size INTEGER NOT NULL,
  records INTEGER NOT NULL,
  created_at TEXT NOT NULL
) STRICT;

-- Payments and issued credits settle an invoice; a void invoice owes nothing.
CREATE VIEW invoice_balances AS
SELECT id, paid, credited,
  CASE WHEN state = 'void' THEN 0 ELSE max(0, total - paid - credited) END AS balance
FROM (
  SELECT i.id, i.state, i.total,
    (SELECT coalesce(sum(p.amount), 0) FROM payments p WHERE p.invoice_id = i.id AND p.reversed_at = '') AS paid,
    (SELECT coalesce(sum(c.total), 0) FROM credit_notes c WHERE c.invoice_id = i.id AND c.state = 'issued') AS credited
  FROM invoices i
);

-- Finalized records are immutable even if application code has a defect.
CREATE TRIGGER invoices_locked BEFORE UPDATE ON invoices WHEN OLD.state <> 'draft' AND (
  NEW.state = 'draft' OR OLD.state = 'void' OR NEW.number IS NOT OLD.number OR NEW.client_id IS NOT OLD.client_id
  OR NEW.owner_id IS NOT OLD.owner_id OR NEW.source_quote_id IS NOT OLD.source_quote_id
  OR NEW.issue_date IS NOT OLD.issue_date OR NEW.due_date IS NOT OLD.due_date OR NEW.currency IS NOT OLD.currency
  OR NEW.tax_mode IS NOT OLD.tax_mode OR NEW.business_json IS NOT OLD.business_json OR NEW.client_json IS NOT OLD.client_json
  OR NEW.shipping_micro IS NOT OLD.shipping_micro OR NEW.subtotal IS NOT OLD.subtotal OR NEW.discount IS NOT OLD.discount
  OR NEW.tax IS NOT OLD.tax OR NEW.shipping IS NOT OLD.shipping OR NEW.total IS NOT OLD.total
  OR NEW.notes IS NOT OLD.notes OR NEW.conditions IS NOT OLD.conditions OR NEW.instructions IS NOT OLD.instructions
  OR NEW.bank IS NOT OLD.bank OR NEW.po IS NOT OLD.po OR NEW.terms IS NOT OLD.terms)
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER quotes_locked BEFORE UPDATE ON quotes WHEN OLD.state <> 'draft' AND (
  NEW.state = 'draft' OR NEW.number IS NOT OLD.number OR NEW.client_id IS NOT OLD.client_id OR NEW.owner_id IS NOT OLD.owner_id
  OR NEW.issue_date IS NOT OLD.issue_date OR NEW.due_date IS NOT OLD.due_date OR NEW.currency IS NOT OLD.currency
  OR NEW.tax_mode IS NOT OLD.tax_mode OR NEW.business_json IS NOT OLD.business_json OR NEW.client_json IS NOT OLD.client_json
  OR NEW.shipping_micro IS NOT OLD.shipping_micro OR NEW.subtotal IS NOT OLD.subtotal OR NEW.discount IS NOT OLD.discount
  OR NEW.tax IS NOT OLD.tax OR NEW.shipping IS NOT OLD.shipping OR NEW.total IS NOT OLD.total
  OR NEW.notes IS NOT OLD.notes OR NEW.conditions IS NOT OLD.conditions OR NEW.instructions IS NOT OLD.instructions
  OR NEW.bank IS NOT OLD.bank OR NEW.po IS NOT OLD.po OR NEW.terms IS NOT OLD.terms)
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER credit_notes_locked BEFORE UPDATE ON credit_notes WHEN OLD.state <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;

CREATE TRIGGER invoices_kept BEFORE DELETE ON invoices WHEN OLD.state <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be deleted'); END;
CREATE TRIGGER quotes_kept BEFORE DELETE ON quotes WHEN OLD.state <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be deleted'); END;
CREATE TRIGGER credit_notes_kept BEFORE DELETE ON credit_notes WHEN OLD.state <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be deleted'); END;

CREATE TRIGGER invoice_items_added BEFORE INSERT ON invoice_items WHEN (SELECT state FROM invoices WHERE id = NEW.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER invoice_items_changed BEFORE UPDATE ON invoice_items WHEN (SELECT state FROM invoices WHERE id = OLD.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER invoice_items_removed BEFORE DELETE ON invoice_items WHEN (SELECT state FROM invoices WHERE id = OLD.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER quote_items_added BEFORE INSERT ON quote_items WHEN (SELECT state FROM quotes WHERE id = NEW.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER quote_items_changed BEFORE UPDATE ON quote_items WHEN (SELECT state FROM quotes WHERE id = OLD.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER quote_items_removed BEFORE DELETE ON quote_items WHEN (SELECT state FROM quotes WHERE id = OLD.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER credit_note_items_added BEFORE INSERT ON credit_note_items WHEN (SELECT state FROM credit_notes WHERE id = NEW.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER credit_note_items_changed BEFORE UPDATE ON credit_note_items WHEN (SELECT state FROM credit_notes WHERE id = OLD.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;
CREATE TRIGGER credit_note_items_removed BEFORE DELETE ON credit_note_items WHEN (SELECT state FROM credit_notes WHERE id = OLD.document_id) <> 'draft'
BEGIN SELECT RAISE(ABORT, 'finalized documents cannot be changed'); END;

CREATE TRIGGER payments_locked BEFORE UPDATE ON payments WHEN OLD.reversed_at <> '' OR NEW.reversed_at = ''
  OR NEW.amount IS NOT OLD.amount OR NEW.currency IS NOT OLD.currency OR NEW.invoice_id IS NOT OLD.invoice_id
  OR NEW.client_id IS NOT OLD.client_id OR NEW.paid_on IS NOT OLD.paid_on OR NEW.owner_id IS NOT OLD.owner_id
BEGIN SELECT RAISE(ABORT, 'recorded payments can only be reversed'); END;
CREATE TRIGGER payments_kept BEFORE DELETE ON payments
BEGIN SELECT RAISE(ABORT, 'recorded payments cannot be deleted'); END;
CREATE TRIGGER receipts_locked BEFORE UPDATE ON receipts WHEN OLD.state = 'void' OR NEW.number IS NOT OLD.number
  OR NEW.amount IS NOT OLD.amount OR NEW.payment_id IS NOT OLD.payment_id OR NEW.business_json IS NOT OLD.business_json
  OR NEW.client_json IS NOT OLD.client_json OR NEW.receipt_date IS NOT OLD.receipt_date
BEGIN SELECT RAISE(ABORT, 'receipts can only be voided'); END;
CREATE TRIGGER receipts_kept BEFORE DELETE ON receipts
BEGIN SELECT RAISE(ABORT, 'receipts cannot be deleted'); END;
CREATE TRIGGER activity_locked BEFORE UPDATE ON activity
BEGIN SELECT RAISE(ABORT, 'activity history cannot be changed'); END;
CREATE TRIGGER activity_kept BEFORE DELETE ON activity
BEGIN SELECT RAISE(ABORT, 'activity history cannot be deleted'); END;
