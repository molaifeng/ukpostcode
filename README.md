# ukpostcode

`ukpostcode` is a pure Go library for fast UK postcode lookups using a local SQLite database powered by `modernc.org/sqlite`.

It is designed for read-heavy applications that want a simple, portable postcode lookup solution without CGO.

## Features

- **Pure Go SQLite runtime**: uses `modernc.org/sqlite`, with no CGO dependency
- **Fast local lookups**: optimized for read-heavy postcode queries
- **Input normalization**: removes spaces and uppercases postcode input before lookup
- **Optional identifier semantics**: empty stored `UPRN` / `UDPRN` values are mapped back to missing pointers in Go
- **Self-contained builder**: includes a tool for rebuilding the SQLite database from upstream postcode source data

## Installation

```bash
go get github.com/molaifeng/ukpostcode
```

## Performance benchmarks

Example benchmark results from this repository on **Apple M1, 8 threads**:

```text
BenchmarkLookupParallel-8    216868    4734 ns/op    2041 B/op    66 allocs/op
```

This corresponds to an average parallel lookup latency of roughly **4.7µs** in the benchmark environment shown above.

> Benchmark results depend on hardware, Go version, dataset snapshot, and runtime conditions.

## Usage

```go
package main

import (
    "fmt"
    "log"

    "github.com/molaifeng/ukpostcode"
)

func main() {
    if err := ukpostcode.Init("./uk_postcodes.db"); err != nil {
       log.Fatalf("initialize database: %v", err)
    }
    defer ukpostcode.Close()

    info, found, err := ukpostcode.Lookup("sw1a 2aa")
    if err != nil {
       log.Fatalf("lookup failed: %v", err)
    }
    if !found {
       log.Fatal("postcode not found")
    }

    fmt.Printf("Postcode: %s\n", info.Postcode)
    fmt.Printf("Country:  %s\n", info.Country)
    fmt.Printf("Town/City: %s\n", info.TownCity)
    fmt.Printf("Lat/Lng:  %f, %f\n", info.Latitude, info.Longitude)
}
```

## Data model

`Lookup` returns the following structure:

```go
type PostcodeInfo struct {
    Postcode     string  `json:"postcode"`
    Line1        string  `json:"line1"`
    Line2        string  `json:"line2"`
    Line3        string  `json:"line3"`
    TownCity     string  `json:"town_city"`
    County       string  `json:"county"`
    Country      string  `json:"country"`
    UPRN         *string `json:"uprn,omitempty"`
    UDPRN        *string `json:"udprn,omitempty"`
    Latitude     float64 `json:"latitude"`
    Longitude    float64 `json:"longitude"`
    ProviderMeta string  `json:"provider_metadata"`
}
```

### Field notes

* `UPRN` and `UDPRN` are exposed as optional pointers in Go.
* `UPRN` and `UDPRN` are only populated when present in the imported source data; otherwise, they are returned as `nil`.
* `UDPRN` is only available when present in the imported source data.

## API notes

* Call `Init()` before `Lookup()`.
* `Lookup()` returns `found=false, err=nil` when the postcode does not exist.
* `Close()` is safe to call even if the package has not been initialized.
* Repeated `Init()` calls replace the previous database handle cleanly.
* The builder stores text fields with non-null default values; lookup logic converts empty `UPRN` and `UDPRN` values back into missing pointers.

## Database setup

The library expects a local SQLite database file. This repository includes `cmd/db_builder` for rebuilding the database from upstream source data.

### Obtaining the database

For most users, the recommended way to obtain the database is to download the packaged database snapshot distributed with project releases (e.g., `uk_postcodes.db.zip`). After downloading, extract it and point `ukpostcode.Init(...)` to the resulting `uk_postcodes.db` file.

If you need the latest upstream data instead of the latest validated project snapshot, you can compile the database locally.

### Placing the database file

The database file does not need to live in a fixed directory. It only needs to be readable by your application process. Common options include placing it in a local `data/` directory or providing the path through environment variables:

```bash
export UKPOSTCODE_DB_PATH=./data/uk_postcodes.db
```

```go
package main

import (
    "log"
    "os"

    "github.com/molaifeng/ukpostcode"
)

func main() {
    dbPath := os.Getenv("UKPOSTCODE_DB_PATH")
    if dbPath == "" {
       log.Fatal("UKPOSTCODE_DB_PATH is not set")
    }

    if err := ukpostcode.Init(dbPath); err != nil {
       log.Fatal(err)
    }
    defer ukpostcode.Close()
}
```

### Local Database Generation

To build or regenerate the database from scratch:

```bash
go run ./cmd/db_builder
```

The builder pipeline will automatically:

1. Reuse the local postcode ZIP archive if already present
2. Download the master archive from Doogal if missing
3. Extract and parse the CSV source data
4. Filter out inactive postcode records (shrinking disk footprint by ~35%)
5. Apply build-time SQLite pragmas to optimize bulk generation into a fresh `uk_postcodes.db` file

#### Rebuild notes

* A locally rebuilt database may contain newer data than the latest published project snapshot.
* If the builder schema changes, remove the old database file and rebuild from scratch.

## Data updates

The SQLite database used by this project is built from upstream postcode data distributed through [Doogal](https://www.doogal.co.uk/), which republishes UK postcode and geographic reference data derived from official public sources.

The upstream dataset is typically updated on a **quarterly basis**, with full snapshots commonly appearing around:

* **February**
* **May**
* **August**
* **November**

### Update policy

This project follows a **stable snapshot** approach:

* Project releases provide validated SQLite snapshots for reproducible development and testing.
* Users who need the latest upstream data can rebuild locally with the builder tool.

This keeps the default developer experience simple and reproducible while still allowing local regeneration when newer upstream data is required.

## Architecture notes

This project uses a **local SQLite database** as its default distribution format.

That choice is intentional:

* Postcode data is largely **read-heavy** and updated on a **quarterly** cadence.
* Lookup latency benefits from **local, in-process access** (eliminating network I/O overhead).
* SQLite keeps the project **simple to deploy**, **portable**, and **usable without external infrastructure**.
* The same database snapshot can be used consistently across local development, testing, and production-style environments.

For many use cases, especially small to medium deployments, shipping a local read-only database per node is a practical tradeoff. It avoids adding a separate network service or central database dependency for a dataset that changes relatively infrequently.

### When local SQLite is a good fit

The default SQLite-based model works well when:

* The workload is dominated by postcode lookups.
* The dataset is treated as a versioned snapshot rather than a real-time source of truth.
* Low operational complexity is more important than centralized storage.
* The service is deployed on a manageable number of nodes.
* Offline or self-contained deployment is desirable.

### When you may want a different deployment model

In larger environments, storing a full database copy on every node may become less attractive. For example:

* Very large fleets where database distribution size becomes a deployment concern.
* Systems that want a single centrally managed copy of the dataset.
* Architectures where postcode lookup is exposed as an internal shared service.
* Platforms with stronger requirements around centralized governance, access control, or coordinated updates.

In those cases, this project can still be used as the **data build and lookup foundation**, while the database itself is distributed or served differently by the consuming system.

### Recommended perspective

This repository should be viewed as a **portable postcode lookup library** and a **builder for reproducible SQLite data snapshots**.

It does **not** require every production system to adopt the same storage topology. Teams with larger deployment footprints can keep the library and data model while choosing a different distribution strategy for the generated database.

## Testing and verification

Run the test suite:

```bash
go test ./...
```

Run benchmarks (skipping standard unit tests for accurate metrics):

```bash
go test -run '^$' -bench=. .
```

Run benchmarks with allocation metrics:

```bash
go test -run '^$' -bench=. -benchmem .
```

## Data source disclaimer

This project is not affiliated with, endorsed by, or maintained by Royal Mail, the Office for National Statistics (ONS), or Doogal.

The packaged SQLite database is a downstream build artifact generated by this project from publicly available upstream postcode data distributed through Doogal. Users should review the original upstream publishers and their licensing or usage terms when evaluating the dataset for production or compliance-sensitive use.

## Upstream reference

* [Doogal](https://www.doogal.co.uk/) — UK postcode, mapping, and geographic data tools

## Project layout

* `ukpostcode.go`: public library API
* `ukpostcode_test.go`: package tests and example
* `cmd/db_builder/main.go`: database build tool
* `go.mod`: module dependencies and toolchain state
