CREATE TABLE orders (
 client_id  varchar(255) COMMENT 'client id',
 country    varchar(255) COMMENT 'country',
 email      varchar(255) COMMENT 'email',
 created_at datetime,
 updated_at datetime
);
ALTER TABLE orders ADD PRIMARY KEY(client_id, country);
CREATE UNIQUE INDEX idx_email ON orders(email);
ALTER TABLE orders ADD CONSTRAINT fk_user_orders FOREIGN KEY (email) REFERENCES user(email);
