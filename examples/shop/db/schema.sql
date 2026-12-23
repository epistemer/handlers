CREATE TYPE order_status AS ENUM ('pending', 'paid', 'shipped', 'cancelled');

CREATE TABLE shop_product (
  id bigint PRIMARY KEY,
  sku text NOT NULL UNIQUE,
  name text NOT NULL,
  price numeric NOT NULL
);
COMMENT ON TABLE shop_product IS 'Product';
COMMENT ON COLUMN shop_product.id IS 'ID';
COMMENT ON COLUMN shop_product.sku IS 'SKU';
COMMENT ON COLUMN shop_product.name IS 'Name';
COMMENT ON COLUMN shop_product.price IS 'Price';

CREATE TABLE shop_order (
  id bigint PRIMARY KEY,
  number text NOT NULL UNIQUE,
  status order_status NOT NULL,
  total numeric NOT NULL
);
COMMENT ON TABLE shop_order IS 'Order';
COMMENT ON COLUMN shop_order.id IS 'ID';
COMMENT ON COLUMN shop_order.number IS 'Number';
COMMENT ON COLUMN shop_order.status IS 'Status';
COMMENT ON COLUMN shop_order.total IS 'Total';

-- What the admin's lists read. models' views generator gives each view a
-- List method (search, filters, sort, paging) and a column set, and the
-- admin declares its tables on those.
CREATE VIEW shop_product_view AS
SELECT id, sku, name, price FROM shop_product;
COMMENT ON COLUMN shop_product_view.id IS 'ID';
COMMENT ON COLUMN shop_product_view.sku IS 'SKU';

CREATE VIEW shop_order_view AS
SELECT id, number, status, total FROM shop_order;
COMMENT ON COLUMN shop_order_view.id IS 'ID';
