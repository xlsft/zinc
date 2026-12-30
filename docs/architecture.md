# Embedding Zinc

**Decision** · Keep the Go API in [zinc.go](../zinc.go) and build the CLI from [cmd/zinc](../cmd/zinc). The supported module path is `github.com/xlsft/zinc`. The [README](../README.md#embed-zinc-in-go) has a complete example.

## Why split the packages?

The old root was a Go program. A consumer could only launch it as a process and parse terminal output. Even a simple check combined flag parsing, signal handling, browser installation, measurement and exit codes. The HTML template and its font also belonged to the same package as browser management.

A thin wrapper around the old command dispatcher would still bind consumers to process-wide streams and signals. Making every implementation package public would commit callers to details such as CDP messages and the dashboard schema. Instead the two entry points share the code that resolves builds, opens a page and collects results.

| Boundary | Owns |
| --- | --- |
| [zinc.go](../zinc.go) | Public options, typed results, browser discovery, installation and page operations |
| [cmd/zinc](../cmd/zinc) | Process exit and final error output |
| [internal/cli](../internal/cli) | Arguments, terminal output, budgets, signals and multi-step commands |
| [internal/browser](../internal/browser) | Browser targets, catalogs, verified installs, profiles and cache locks |
| [internal/driver](../internal/driver) | Disposable sessions, CDP and WebDriver BiDi |
| [internal/audit](../internal/audit) | Page navigation, metrics, network events, screenshots and axe-core |
| [internal/field](../internal/field) | CrUX and PageSpeed data, snapshots and the shared field cache |
| [internal/report](../internal/report) | HTML, the bundled font, thumbnails and Lighthouse summaries |
| [internal/storage](../internal/storage) | Data directories, serialized JSON and atomic publication of individual files |

## Lifetime and ownership

1. Validate the URL and options before acquiring a browser. Callers pass a context. Only the CLI subscribes to OS signals.
2. For managed builds, hold a shared cache lock through browser shutdown. Serializing publication of each build lets another caller reuse a completed download. Pruning takes the exclusive lock.
3. Start a disposable session with a separate timeout after resolving the browser. Close the session on every return path. The driver handles protocol events while waiting for its current response. Keep calls on one session serial.
4. Return measurements, image bytes or accessibility findings. The caller decides where to write results and how to treat failed checks. A missing timing is distinct from a zero measurement.

## Scope and follow-up

- The CLI build target changed to `./cmd/zinc`. Release tooling must build this package on every platform. Binary names, flags, cache layout and JSON keys stay compatible.
- The Go entry points share the user cache and download browser builds by default. A caller needing its own cache root would benefit from an explicit client option. Changing HOME in a running application would affect other goroutines.
- Context cancellation covers HTTP requests, lock waits and browser sessions. Local archive extraction and platform helpers may finish before cancellation takes effect.
- Lighthouse still invokes Node.js. Multi-device dashboards, comparisons, interactive vitals and field-data fallback are CLI workflows. Define their partial-result and warning semantics before extending the Go API.

## Verification

Run `go test -race -coverpkg=./... -coverprofile=coverage.out ./...` and inspect `go tool cover -func=coverage.out`. Cross-package coverage counts the public calls exercised by [the consumer tests](../internal/integration/embed_test.go).

The real-browser job installs Chrome Stable and Firefox ESR. With those builds available, run `ZINC_TEST_AUDITS=1 go test -count=1 ./internal/cli ./internal/integration`. The integration tests serve local pages, check screenshots and audit findings, and cancel a navigation while the server holds the request open.
