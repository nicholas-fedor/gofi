# Storage

- Use `modernc.org/sqlite`. Do not add `mattn/go-sqlite3`, BadgerDB, or viper.
- Use one writer connection and a pool of readers.
- Run each migration in `BEGIN IMMEDIATE`. Back up the database with `VACUUM INTO` first.
- Refuse to open a database with a newer schema than the binary knows.
- Each table belongs to one package. Other packages read and write its rows through that package. The test in `internal/store/tables` lists the owners and fails on a query from anywhere else.
- Store cover art in the cache directory and never in the database.
- In a test, open a database with `storetest.Open` and a session on `storetest.DataDir`. Both start from a copy that is migrated once for each test program. Use `store.Open` on an empty folder only when the test covers migrations or a missing database.
