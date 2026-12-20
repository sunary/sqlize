CREATE TABLE orders (
 client_id VARCHAR(255),
 country   VARCHAR(255),
 email     VARCHAR(255),
 created_at TIMESTAMP,
 updated_at TIMESTAMP
);
COMMENT ON COLUMN orders.client_id IS 'client id';
COMMENT ON COLUMN orders.country IS 'country';
COMMENT ON COLUMN orders.email IS 'email';
ALTER TABLE orders ADD PRIMARY KEY(client_id, country);
CREATE UNIQUE INDEX idx_email ON orders(email);
ALTER TABLE orders ADD CONSTRAINT fk_user_orders FOREIGN KEY (email) REFERENCES "user"(email);
