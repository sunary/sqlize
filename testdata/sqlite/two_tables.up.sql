CREATE TABLE "table_a" (
 "id"   INTEGER PRIMARY KEY AUTOINCREMENT,
 "name" TEXT NOT NULL
);

CREATE TABLE "table_b" (
 "id"            INTEGER PRIMARY KEY AUTOINCREMENT,
 "unique_number" INTEGER UNIQUE,
 "a_id"          INTEGER
);
