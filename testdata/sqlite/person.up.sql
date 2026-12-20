CREATE TABLE person (
 id         INTEGER AUTO_INCREMENT PRIMARY KEY,
 name       VARCHAR,
 age        INTEGER,
 is_female  INTEGER,
 created_at TEXT DEFAULT "CURRENT_TIMESTAMP"
);
