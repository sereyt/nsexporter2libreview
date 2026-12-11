# AGENTS.md

Guidance for coding agents working on this repository.

## Project

`nsexport` (module `github.com/blutz1982/go-nsexporter-libreview`) is a Go CLI that
exports diabetes data from **Nightscout** to **LibreView**. It is a Go port of the
Node.js project `nightscout-to-libreview`.

- Go module version: `go 1.22.3` (newer toolchains are fine)
- CLI: Cobra; config: gookit/config (YAML + `${ENV | default}`); logging: zerolog
- `CGO_ENABLED=0` for all release builds
- App version is injected at build time from `version.txt` into `internal/version`

## Repository layout

| Path | Purpose |
|---|---|
| `main.go` | entry point: sets up zerolog, signal context, runs root command |
| `cmd/` | Cobra commands and wiring between packages |
| `pkg/env/` | settings, CLI flags, config loading, date range resolution |
| `pkg/nightscout/` | Nightscout API client (v1/v2) and typed collections |
| `pkg/rest/` | small Kubernetes-style REST client: request builder, JSON serializer, auth round-trippers |
| `pkg/libreview/` | LibreView API client: auth, measurement import, new sensor |
| `pkg/transform/` | Nightscout → LibreView data mapping |
| `pkg/nsgraph/` | PNG glucose chart (go-chart + embedded font) |
| `pkg/printer/` | JSON/YAML output for the hidden `list` commands |
| `internal/version/` | build info and `-ldflags` version injection |
| `config.yaml` | example config (env placeholders) |
| `Makefile`, `Dockerfile` | release builds and container image |

## Main export flow (`cmd/libreview.go`)

1. Resolve period with `settings.DateRange()`:
   `--date-from/--date-to`, or `--date-offset` (relative to now), otherwise today.
2. Build a Nightscout client (`getNightscoutClient`): `apiSecret` (SHA-1 header)
   takes precedence over `apiToken` (JWT); anonymous access is allowed.
3. Fetch insulin and carbs treatments, optionally filter by `--last-ts-file` (+1 min).
4. Fetch `sgv` entries, filter by last timestamp, downsample to `--min-interval`.
5. Build **scheduled** entries from the downsampled series and **unscheduled**
   entries by an additional randomized downsample around `--scan-frequency`
   (default 90 min ±30%).
6. Optionally build a `sensorstart` generic entry for `--install-new-sensor-sn`.
7. Select the requested `--measurements`, authenticate to LibreView, call
   `ImportMeasurements`, log counts, and persist the last timestamp.

## Build

Preferred (Unix / Git Bash):

```bash
make build      # native binary in build/
make all        # native + windows amd64/arm64/386 + linux armv7/arm64
```

`make` may be unavailable on Windows. Equivalent PowerShell (as done for releases):

```powershell
$version = (Get-Content version.txt -Raw).Trim()
$mod = (go list -m)
$ldflags = "-X $mod/internal/version.version=$version -X main.app=nsexport"
$env:CGO_ENABLED = "0"
New-Item -ItemType Directory -Force build | Out-Null

# native (windows/amd64 in this workspace)
go build -ldflags "$ldflags" -o build/nsexport .

# cross-compile: set GOOS/GOARCH/GOARM per target, e.g.
$env:GOOS="linux"; $env:GOARCH="arm"; $env:GOARM="7"
go build -ldflags "$ldflags" -o build/nsexport-linux-armv7 .
```

Release artifact names match the `Makefile`: `nsexport`,
`nsexport-windows-{amd64,arm64,386}.exe`, `nsexport-linux-armv7`,
`nsexport-linux-arm64`, plus the copies `nsexport.exe` and `nsexport-arm`.

Docker image: `make build-image` (requires Docker; not available in every
environment).

## Test and checks

```bash
go build ./...
go vet ./...
go test ./...
```

Tests exist for `pkg/env`, `pkg/nightscout`, `pkg/libreview`, and `pkg/transform`.
There are no tests for `cmd/`; keep command logic thin and testable in packages.

## Run examples

```bash
nsexport config default --config config.yaml
nsexport config set nightscout.url https://your.nightscout.domain
nsexport config print --config config.yaml

nsexport libreview --config config.yaml --date-offset=24h --last-ts-file=./last.ts
nsexport libreview --config config.yaml \
  --date-from=2023-09-08T10:50 --date-to=2023-09-08T18:00 \
  --ts-layout="2006-01-02T15:04"
```

Hidden commands (not shown in help): `list {treatments,glucose,devices}`,
`create treatment`, `delete treatment`, `graph`, `libreauth`, `libre-new-sensor`.

## Configuration

`config.yaml` keys:

```yaml
nightscout:
  url: ...
  httpTimeout: 60s   # optional, Go duration string
  apiToken: ...      # JWT flow; ignored if apiSecret is set
  apiSecret: ...     # takes precedence over apiToken
libreview:
  httpTimeout: 60s   # optional, Go duration string
  auth: {username, password}
  importConfig:
    apiEndpoint: https://api.libreview.ru
    culture: ru-RU
    domain: Libreview
    gatewayType: FSLibreLink.Android
    uom: mmol/L
    deviceSettings: { ... }   # uniqueIdentifier is required
```

Values support `${ENV_VAR}` and `${ENV_VAR | default}` interpolation
(gookit/config `ParseEnv`).

## Invariants and gotchas

- **Never mutate `http.DefaultClient`.** Nightscout auth headers must not leak
  into LibreView requests. Constructors create their own `http.Client` with a
  cloned transport and a configurable timeout: `nightscout.httpTimeout` /
  `libreview.httpTimeout` (YAML duration strings, default 60s), overridden by
  `--http-timeout` when the flag is explicitly set. Resolve it through
  `settings.NightscoutHTTPTimeout()` / `LibreviewHTTPTimeout()`
  (`newHTTPClient`/`defaultTransport` in `pkg/nightscout/client.go`,
  `normalizeHTTPTimeout` in `pkg/libreview`). Non-positive explicit flag values
  are rejected by `EnvSettings.Validate`; non-positive per-section config values
  are rejected while loading the config.
- **Validate sampling flags.** `--scan-frequency` and `--min-interval` must be
  positive: `rand.Intn(0)` panics. `parseImportOptions` enforces this before any
  network call.
- **Empty data must not abort unrelated exports.** Post only when at least one
  of the *selected* measurements has entries; do not require both glucose
  series to be present (insulin/food-only exports are valid).
- **Timestamps:** `GlucoseEntry.Timestamp()` prefers `date`, then `dateString`,
  then `created_at`. `FactoryTimestamp()` prefers `sysTime` and falls back to
  `Timestamp()`. Never send zero timestamps to LibreView. Treatments without
  `created_at` are filtered out with `TreatmentHasTimestamp`.
- **`--last-ts-file`** is written from the latest exported glucose entry,
  falling back to treatments/generic for non-glucose exports
  (`MeasurementLog.LastTimestamp`). It is advanced whenever the import status is
  0; zero `MeasurementCounts` is not treated as a failure because LibreView may
  omit counts even after storing entries. Only a missing file is treated as "no
  timestamp" (`errors.Is(err, os.ErrNotExist)`). Treatments newer than the last
  glucose entry may be re-sent; stable record numbers should let LibreView
  deduplicate them (using the max across all series would risk skipping glucose
  instead). The cursor is saved with `RFC3339Nano` and filters use a strict
  `After(lastTS)`; never reintroduce an artificial one-minute slack, it created
  a permanent blind spot.
- **Downsampling** uses absolute time distance and skips entries with no
  timestamp (`pkg/nightscout/glucose.go`).
- **LibreView response:** top-level `status != 0` is an error (include `reason`).
  `MeasurementCounts` is a pointer — `nil` means the field was omitted;
  present-but-zero does not imply failure (the API can return zeros even after
  storing entries). Use `result.Status` as the success signal.
- **Randomized unscheduled interval** (`--scan-frequency`) means tests must not
  assert on exact unscheduled timestamps.
- **Config** uses an isolated gookit instance (`env.NewConfig`);
  `LoadConfig`, `SaveConfig`, `DumpConfig` and `LoadDefaultConfig` all operate
  on the session instance and keep the typed accessors populated. Save through
  `env.SaveConfigFile` so the file gets `0600` permissions (it may contain
  credentials). Do not reintroduce the `config.Default()` singleton.
- **JSON tags are the wire contract.** Keep `pkg/libreview/api.go` tags exact;
  LibreView silently ignores malformed/extra payload shapes.
- **Token logging stays masked** (`maskToken`); never log a full user token.
- **Line endings:** the repository is checked out with CRLF on Windows. Running
  `gofmt -w` over the whole tree converts files to LF and produces noisy diffs.
  Format only the files you touch (or restore CRLF afterwards).

## Code style

- Keep packages small and focused; expose interfaces where consumers need them.
- Collections follow the existing `Append` / `Visit` / `Filter` pattern.
- Wrap errors with context (`github.com/pkg/errors` or `fmt.Errorf` with `%w`).
- Use structured zerolog logging (`log.Info().Str(...).Msg(...)`), not `fmt.Print`,
  except for command output.
- Prefer table-free, straightforward Go; avoid new dependencies unless necessary.

## Before submitting

Run `go build ./...`, `go vet ./...`, and `go test ./...`. If behavior changed,
update `README.md` / `CHANGELOG.md` and extend the relevant package tests.
