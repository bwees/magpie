# ant for queries and migrations

GORM took the names of tables and columns as text, so a wrong name failed only when the query ran. The schema was in the goose files and again in the models. [ant](https://github.com/skudra-go/ant) checks the columns and their types at compile time, and the models are the source of the schema.

- The models are in `server/internal/database/models`. `mise run schema <name>` writes a migration for a change of the models. A test fails when the migrations and the models disagree.
- Only a repository reads and writes tables. `database.Tables(ctx, db)` gives the tables in the transaction of `ctx`, or on the read-only pool.
- `Tables` is a function and not a method of `DB`, because each package that knows the type `models.Tables` builds all methods of all ant tables again. This takes half a minute for each package.

An existing database moves one time. Version 0.14 applies the last goose migrations, makes each table again as ant defines it, and records the first ant migrations as applied. A `PRE_MIGRATION` backup comes first. Version 0.15 removes goose and `server/internal/database/legacy`, so an older database must start version 0.14 one time.

The binary is larger: 65 MB instead of 42 MB.
