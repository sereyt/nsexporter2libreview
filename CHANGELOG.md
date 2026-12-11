## [Unreleased]

### Breaking

* `nightscout.New`, `nightscout.NewWithJWTToken`, `nightscout.NewWithAPISecret`, `nightscout.NewJWTToken` and `libreview.NewWithConfig` now require an explicit HTTP timeout argument; pass `0` to use the package default (`60s`)

### Fix

* validate `--scan-frequency` and `--min-interval` instead of panicking on zero/negative values
* add HTTP timeouts for Nightscout and LibreView requests
* make the HTTP timeout configurable via `--http-timeout` (default `60s`)
* support per-section HTTP timeouts (`nightscout.httpTimeout`, `libreview.httpTimeout`); the flag overrides both
* keep the last timestamp file updated for unscheduled-only and insulin/food-only exports, and advance it on `status=0` even when LibreView reports zero `MeasurementCounts` (the API may omit counts after a successful import)
* remove the artificial one-minute gap in the last timestamp filter and store the cursor with sub-second precision
* report a zero-entry import for any exported measurement, not only glucose
* restrict config file permissions to `0600` because it may contain credentials
* document that treatments newer than the last glucose entry may be re-sent; stable record numbers should let LibreView deduplicate them
* skip treatments without `created_at` instead of sending zero factory timestamps
* avoid a panic when a Nightscout device status entry has no `uploader`
* treat only a missing timestamp file as "no timestamp"; other read errors are reported
* mask the LibreView token in debug logs
* unify config loading/saving on an isolated gookit config instance
* fix error message typos

## [1.5.1] (2024-09-20)

### Feat

* add api-secret support for auth

nigthscout YAML section:
```yaml
nightscout:
  apiToken: XXXXXXX
  apiSecret: XXXXXX
  url: http://your-url
```

If both the apiToken and apiSecret fields are specified, the API-secret value takes precedence

## [1.4.3] (2024-07-02)

### Fix

* corrected parser for glucose entry date type (int64 -> float64)

solves the problem:
```bash
2024-07-02T14:21:13+03:00 FTL An error has accured error="nightscout client: cant retreive list glucose entries: strconv.ParseInt: parsing \"1719918959509.336\": invalid syntax"
```


## [1.4.1] (2024-05-06)

* The field used to sample glucose has been changed.

```
was: dateString - string
stato: date - unixMilliseconds
```

## [1.2.1-beta] (2023-10-17)

* Added experimental commands for creating and viewing some Nightscout objects (hidden commands).
* Maken more informative output of some errors.

## [1.2.0-beta] (2023-09-30)

### New

* Added the ability to export long-acting insulin Lantus and Toujeo from xDrip+ (xDrip+ must be configured for multiple insulin profiles. E.g. very-fast Fiasp insulin and long-acting Lantus insulin)

## [1.1.0-beta] (2023-09-26)

### Fix

* corrected type for carbohydrates (int -> float64)

### New

* Added commands for generating, editing and viewing the configuration file
