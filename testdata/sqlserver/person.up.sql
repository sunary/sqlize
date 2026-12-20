CREATE TABLE person (
 id         int(11) AUTO_INCREMENT NOT NULL PRIMARY KEY,
 name       varchar(64) NULL,
 age        int(11) NULL,
 is_female  tinyint(1) NULL,
 created_at datetime NULL
);
CREATE UNIQUE INDEX idx_name_age ON person(name, age);
