# Flat layers instead of contexts in packages

This replaces [ADR 0001](0001-context-boundaries-and-contracts.md).

The server has one package for each layer: `controllers`, `middleware`, `workflows`, `services`, `providers`, `repositories`, `clients` and `database`. The data types are in `dtos`, `events`, `domain` and `database/models`. A file name starts with its area, such as `library_scan.go`.

- A service never calls a different service. It publishes an event, or it reads and writes through a repository. `services.Base` gives each service all repositories.
- Only a workflow uses more than one service. There are two: the import from Sonarr and Radarr, and the transcode loop.
- `gusset.Rules` in `internal/app` checks these rules at each start.
- A handler of an event runs in the transaction of its publisher. If the handler fails, the complete change is undone.
- An interface exists only for an outside system. Tests use the real repositories on a real database, and fakes only for outside systems.

With contexts in packages, each read from a different area needed an interface, an in-memory fake and a contract test. This was about 3,700 lines, and the fakes accepted data that the database refuses. The boundaries also needed 18 lint rules. One person maintains Magpie in one process, so this cost had no use.

We accept that a repository can now be used from each service, and that only a review finds a service that changes the tables of a different area.
