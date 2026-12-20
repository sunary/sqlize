CREATE TABLE person (
 id         INTEGER AUTO_INCREMENT PRIMARY KEY,
 name       VARCHAR,
 age        INTEGER,
 is_female  INTEGER,
 created_at TEXT DEFAULT "CURRENT_TIMESTAMP"
);
CREATE UNIQUE INDEX idx_name_age ON person(name, age);
