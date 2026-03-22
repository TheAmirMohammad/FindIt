# Benchmarks (self-measured)

All numbers below were produced on the machine in the table, against the **in-memory store** (brute-force vector scan, BM25 in process) with a 3,000-item synthetic catalog. They do **not** include Postgres, pgvector, Redis or network latency: those were not available on the machine used to build this project. Treat them as the cost of the Go ranking pipeline, not as end-to-end production numbers.

| | |
|---|---|
| CPU | Apple M2 Pro, 10 cores |
| RAM | 16 GB |
| Go | 1.26.0, darwin/arm64 |
| Catalog | 3,000 items, seed 42 |

## HTTP load (`go run ./cmd/loadtest -d 10s -c N`)

Real HTTP over loopback to an in-process server. Every request carries a different price filter so the snapshot cache is not hit.

| clients | requests | errors | QPS | p50 | p95 | p99 |
|---|---|---|---|---|---|---|
| 1 | 4,638 | 0 | 464 | 2.19 ms | 2.43 ms | 2.73 ms |
| 16 | 34,865 | 0 | 3,486 | 3.90 ms | 9.78 ms | 15.06 ms |

## Pipeline micro-benchmark (`go test -bench . -benchmem ./internal/search`)

`BenchmarkHybridSearch` ("red jaket under 100", rewrite + both retrievers + RRF): 1.15 ms/op, 276 KB/op, 538 allocs/op.

## Relevance

See [evals/REPORT.md](../evals/REPORT.md) (regenerate with `go run ./cmd/eval`).
