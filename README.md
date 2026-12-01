# Concurrent URL Health Checker

A command-line Go program that reads URLs from a file, checks them concurrently, and reports whether each request succeeded, failed, or timed out. This project was built as a Go Advanced Concepts assignment and includes a bounded worker pool, table-driven tests, a benchmark, and cancellation on Ctrl+C or SIGTERM.

## Project Overview

The application sends an HTTP GET request for each non-empty line in an input file. It returns one result per URL, including its HTTP status, request duration, and any error. The command-line application then prints each result and a summary of the totals.

## Features

- Read URLs from a configurable file; blank lines are ignored.
- Check URLs concurrently with a configurable number of workers.
- Apply a 3-second timeout to each HTTP request.
- Preserve all URL results, including errors and timeouts.
- Print per-URL results and a count and elapsed-time summary.
- Cancel in-progress requests when interrupted with Ctrl+C or SIGTERM.
- Use local `httptest` servers in tests and benchmarks; they do not rely on public websites.

## Bonus Features

- **Bonus 1 — `errgroup.SetLimit`:** The worker pool uses `errgroup.Group` with a concurrency limit.
- **Bonus 2 — Benchmark:** `BenchmarkCheckURLs` measures worker-pool checks against a local test server and reports allocations.
- **Bonus 3 — Graceful cancellation:** `signal.NotifyContext` passes Ctrl+C and SIGTERM cancellation through the workers to their HTTP requests.

## Project Structure

```text
URL_health_Checker/
├── main.go          # Flags, input loading, signal handling, output, and summary
├── checker.go       # Result, Check, and the bounded CheckURLs worker pool
├── checker_test.go # Table-driven tests and BenchmarkCheckURLs
├── go.mod           # Module and dependency versions
├── go.sum           # Module checksums
├── urls.txt         # Sample input URLs
└── README.md        # Project documentation
```

## Requirements and Dependencies

- Go **1.27.2 or later**, matching the `go` directive in `go.mod`.
- The project uses Go standard library packages for HTTP, contexts, flags, signals, input, and tests.
- `golang.org/x/sync` provides `errgroup`; it is the optional assignment bonus dependency and is required to build this bonus-enabled version of the project. Go modules download it using `go.mod` and verify it using `go.sum`.
- The application checks the URLs supplied by the user. Tests and benchmarks use only local `httptest` servers.

## Installation and Setup

Open a terminal in the project root and download the module dependency:

```bash
go mod download
```

Then run the application with the default input file and worker count:

```bash
go run .
```

## Input File Format

The input is a plain text file with one URL per line. Empty lines are ignored, and surrounding whitespace is trimmed. The included `urls.txt` contains:

```text
https://go.dev
https://pkg.go.dev
https://example.invalid
https://gobyexample.com
```

## How to Run the Application

Run with defaults (`urls.txt` and 4 workers):

```bash
go run .
```

Choose the file and worker count explicitly:

```bash
go run . -file urls.txt -workers 4
```

The process exits with an error if the input file cannot be opened or read, or if the worker count is not positive.

## Command-Line Flags

| Flag | Default | Description |
| --- | --- | --- |
| `-file` | `urls.txt` | Path to the input URL file. |
| `-workers` | `4` | Number of concurrent URL checks; must be a positive integer. |

## How the Concurrent Worker Pool Works

`CheckURLs` preallocates a result slot for every input URL and submits one task per URL to an `errgroup.Group`. `g.SetLimit(workers)` bounds the number of active tasks: when the limit is reached, submitting another task waits for an active task to finish. Each task calls the existing `Check` function and writes to its own result index. After `g.Wait()` completes, the full result slice is returned in input order.

Each task returns `nil` to the errgroup. A URL failure or timeout is stored in that URL's `Result.Err`; it does not cause the group to cancel the other checks.

## Why the Default Worker Count Is 4

Four workers provide a modest amount of concurrency for the small sample input while limiting the number of simultaneous requests and open connections. It is a practical starting point, not a universally optimal value. Use `-workers` to adjust concurrency for the size of the input, network conditions, and available resources.

## Context Timeout and Error Handling

Every call to `Check` derives a request context with a **3-second timeout** from its parent context. The context is attached to the HTTP GET request, and its cancel function is deferred. The HTTP response body is closed after receiving a response.

Request errors are wrapped with the URL using `fmt.Errorf("...: %w", err)`. The `%w` verb preserves the underlying error for inspection. The CLI detects request timeouts with `errors.Is(err, context.DeadlineExceeded)`.

A received HTTP response is considered reachable regardless of its status code. For example, **HTTP 500 has no request error and is classified as UP**; the status code is still available in `Result.Status`. The application classifies outcomes by `Err`: nil means UP, a deadline exceeded error means TIMEOUT, and any other error means DOWN.

## UP, DOWN, and TIMEOUT Classification

- **UP:** The HTTP request returned a response (`Result.Err == nil`), including responses such as HTTP 500.
- **TIMEOUT:** The request error matches `context.DeadlineExceeded` through `errors.Is`.
- **DOWN:** The request failed for another reason, such as an invalid URL or DNS lookup failure.

The CLI prints the response duration for UP results. For DOWN and TIMEOUT results, it prints the error on the following line.

## Sample Output

Illustrative only; live statuses and durations depend on network and DNS conditions.

```text
UP       https://go.dev                           212ms
UP       https://pkg.go.dev                       180ms
DOWN     https://example.invalid
         check "https://example.invalid": Get "https://example.invalid": dial tcp: lookup example.invalid: no such host
TIMEOUT  http://localhost:9000/slow
         check "http://localhost:9000/slow": context deadline exceeded

Checked 4 URLs in 3.02s
2 up  |  1 down  |  1 timed out
```

The summary counts every result returned by `CheckURLs`; the UP, DOWN, and timed-out counts add up to the number of checked URLs.

## Testing Instructions

Run all tests:

```bash
go test ./...
```

The table-driven tests cover HTTP 200, HTTP 500 as a reachable response, an invalid URL, a request timeout, multiple URLs, and an empty URL list. Tests use `httptest.NewServer` and do not depend on external websites.

Run coverage:

```bash
go test -cover
```

Run static analysis:

```bash
go vet ./...
```

Format the Go files:

```bash
gofmt -w main.go checker.go checker_test.go
```

### Race Detector on Windows

Run the race detector with:

```bash
go test -race ./...
```

Race-detector validation was successfully executed on Windows using MSYS2 UCRT64 GCC with CGO enabled.

```bash
go test -race ./...
ok      urlcheck        7.055s
```

## Benchmarking

Run the `CheckURLs` benchmark with allocation reporting:

```bash
go test -run=^$ -bench=BenchmarkCheckURLs -benchmem
```

The benchmark prepares four local URLs before timing, uses four workers, reports allocations, and verifies that every input URL has a returned result. Timing and allocation figures vary by machine and runtime conditions.

## Graceful Cancellation Using Ctrl+C

The CLI creates a context with `signal.NotifyContext` for `os.Interrupt` (Ctrl+C) and `SIGTERM`, and defers the returned stop function. That signal-aware context is passed to `CheckURLs` and then to each `Check`. When a signal arrives, the parent context is canceled, which cancels in-progress HTTP requests through their request contexts. Each request still has its own 3-second timeout. The worker tasks finish and results are reported through the existing output and summary flow.

## Technologies Used

- Go and the standard library (`net/http`, `context`, `flag`, `os/signal`, `syscall`, `bufio`, `testing`, and `net/http/httptest`).
- `golang.org/x/sync/errgroup` for the optional bounded-worker-pool bonus.

## Assignment Requirements Checklist

- [x] Read URLs from a file using `-file`; ignore empty lines.
- [x] Configure a positive worker count using `-workers`.
- [x] Check URLs concurrently with a bounded `errgroup.SetLimit` worker pool.
- [x] Apply a 3-second context timeout per request.
- [x] Wrap request errors with `%w` and detect timeouts using `errors.Is`.
- [x] Return and report every URL result; treat HTTP 500 as a reachable response.
- [x] Print individual results, total elapsed time, and an outcome summary.
- [x] Include table-driven tests and a local-server benchmark.
- [x] Cancel requests on Ctrl+C or SIGTERM.
- [x] Race-detector validation passed using MSYS2 UCRT64 GCC with CGO enabled.

## ScreenShots

<img width="1600" height="847" alt="image" src="https://github.com/user-attachments/assets/43aef402-c520-4265-947f-6188b7de802e" />


<img width="1600" height="899" alt="image" src="https://github.com/user-attachments/assets/25f8b229-31b2-4246-bff6-7ff0127192f5" />




