# RE:NASCIDO: the code

The whole program lives here, in Go: the Resident Evil Re:Verse local server, the bots, the launcher, the in-game panel (F8), installation and update. It all becomes a single file, `RE-NASCIDO.exe`.

To learn what the project is and how to play, read the [main README](../README.md).

## Where each thing is

| Folder | What it holds |
| --- | --- |
| `cmd/re-nascido` | the program's entry point |
| `internal/launcher` | the interface (Direct2D), with the texts in Portuguese, English and Spanish |
| `internal/panel` | what the launcher asks to be done: start the server, open the game, settings |
| `internal/server`, `internal/httpapi`, `internal/lobby`, `internal/signaling` | the server: login, rooms, matches and the conversation between games |
| `internal/bots`, `internal/brain`, `internal/nav` | the bots: how they join a match, how they decide and how they walk the map |
| `internal/overlay` | the panel that opens over the game |
| `internal/setup`, `internal/update` | installation, visual, packs and update |
| `docs` | architecture, protocol, bots and navigation |

## Building

Use `build.ps1` at the repository root: it tests and produces `dist/RE-NASCIDO.exe`. For the program only, inside this folder:

```
go vet ./... && go test -count=1 ./internal/... && go build -trimpath -ldflags "-H windowsgui" -o RE-Nascido.exe ./cmd/re-nascido
```

## License

MIT, in the [`LICENSE`](LICENSE) file. Fan project, not affiliated with Capcom.
