# FindIt

Hybrid product search: keyword (Postgres full-text) and vector (pgvector) retrieval run concurrently in a Go API, are fused by rank, optionally re-ranked with a user's recent behaviour, and can be explained signal by signal.

## Problem

Keyword search misses typos and synonyms; vector search misses exact attributes and constraints ("under 50"). Combining them raises the questions this project answers explicitly: how to fuse scores that live on different scales, how to paginate while rankings move, what to do for items and users with no data, and what happens when one retriever is down.

## Architecture

```mermaid
flowchart LR
  C[client] --> API[Go API<br/>gin, /metrics, /healthz]
  API --> RW[query rewriter<br/>typo, synonyms, price]
  RW --> KW[keyword retriever<br/>Postgres GIN tsvector]
  RW --> VE[embedder] --> VR[vector retriever<br/>pgvector HNSW]
  KW --> F[RRF fusion k=60]
  VR --> F
  F --> P[personalization re-rank]
  P --> S[(Redis snapshot<br/>cursor + cache)]
  R[(Redis<br/>recent items, sessions)] --> P
  API -- POST /events --> R
  API -- co-view pairs --> PG[(Postgres)]
  J[Python batch job<br/>embeds new items] --> PG
  I[ingest<br/>synthetic catalog] --> PG
  API --> PG
  API --> M[Prometheus -> Grafana]
```

## Run it

Full stack (Postgres+pgvector, Redis, ingest, Python embed job, API, Prometheus, Grafana):

```bash
docker compose up --build
curl "localhost:8080/search?q=red+jaket+under+100"
curl "localhost:8080/debug/explain?q=red+jaket+under+100"
```
Grafana at :3000 (dashboard "FindIt"), Prometheus at :9090.

Without Docker (in-memory store and signals, same engine):

```bash
make data && make demo        # STORE=memory, listens on :8080
make test lint eval bench
```

Config: `.env.example`. API: [api/openapi.yaml](api/openapi.yaml).

## Endpoints

`GET /search?q=&filters=&strategy=&user=&limit=&cursor=`, `GET /items/{id}/similar`, `POST /events`, `GET /recommendations/{user}`, `GET /debug/explain?q=`, `GET /healthz`, `GET /metrics`.
Filters: `category=a,b;price=10..50;available=true`. Responses carry a `scores` block per result; `degraded` lists unavailable components.

Sample `scores` for the top hit of "red jaket under 100" (rewritten to "red jacket" + `max_cents=10000`, notes show `typo jaket -> jacket`):
`keyword_rank 1, vector_rank 1, keyword_rrf 0.01639, vector_rrf 0.01639, personalization 0, final 0.03279`.

## Definition of done

1. Strategy comparison: [evals/REPORT.md](evals/REPORT.md), below.
2. `/debug/explain` returns the rewrite, both candidate lists, and per result the RRF contribution of each signal plus the personalization term; `final` is their sum (tested).
3. Vector failure degrades to keyword results with `degraded:["vector"]` (tested by injecting a store error).

## Evaluation

60 judged queries (12 each: exact attribute, typo, synonym, price constraint, personalized), 3,000 synthetic items, k=10. **How the judgments were built:** the catalog generator keeps hidden ground-truth attributes per item (product type, colour). Each query is generated from those attributes with a fixed seed; an item is grade 2 if it satisfies every constraint in the query, grade 1 if it is the right product type only, else 0. Personalized queries use simulated users whose history is purchases in one colour. No human judged anything and the engine did not produce the labels, but the set is synthetic and the labels follow the generator's own vocabulary, so absolute numbers are optimistic. Recall@10 / NDCG@10:

| strategy | exact | typo | synonym | price | personalized | all |
|---|---|---|---|---|---|---|
| keyword, no rewrite | 1.00 / 0.97 | 0.00 / 0.00 | 1.00 / 0.93 | 0.56 / 0.55 | 1.00 / 0.46 | 0.71 / 0.58 |
| keyword + rewrite | 1.00 / 0.99 | 1.00 / 1.00 | 1.00 / 0.98 | 1.00 / 1.00 | 1.00 / 0.43 | 1.00 / 0.88 |
| vector only | 0.68 / 0.81 | 0.63 / 0.78 | 0.68 / 0.81 | 1.00 / 1.00 | 1.00 / 0.47 | 0.80 / 0.77 |
| hybrid (RRF) | 0.93 / 0.96 | 0.93 / 0.97 | 0.93 / 0.93 | 1.00 / 1.00 | 1.00 / 0.45 | 0.96 / 0.86 |
| hybrid + personalization | 0.93 / 0.96 | 0.93 / 0.97 | 0.93 / 0.93 | 1.00 / 1.00 | 1.00 / 0.74 | 0.96 / 0.92 |

Where each wins and loses (on this data):
- **Query rewriting is the biggest lever**: typo queries go from 0 to 1.0 recall; price phrases become filters.
- **Keyword + rewrite beats plain hybrid** here. The hash embedder is lexical, so the vector list mostly adds noise and RRF's equal weights let it dilute a good keyword ranking. A real semantic embedding model could change this; it is not tested here.
- **Vector-only** is worst on exact and synonym queries and only ties when a filter does the work.
- **Personalization** lifts NDCG on personalized queries from 0.45 to 0.74 and is a no-op for users without history, so it does not hurt other kinds.
- Ties on recall are common because at most 10 items are relevant per query in a 3,000-item catalog; NDCG separates the strategies better.

## Performance (in-memory store, not Postgres)

16 concurrent clients over loopback, 3,000 items: 3,486 QPS, p50 3.9 ms, p95 9.8 ms, p99 15.1 ms, 0 errors; single client p50 2.2 ms. Apple M2 Pro. Details and caveats: [benchmarks/RESULTS.md](benchmarks/RESULTS.md).

## Design decisions

[docs/decisions](docs/decisions): 0001 one Postgres for FTS+vectors, 0002 offline hash embedder, 0003 RRF fusion, 0004 snapshot pagination, 0005 bounded personalization, 0006 rule-based rewriter, 0007 degrade without vector.

Traps handled: fusion by rank not score (0003); stable pagination via snapshot with 410 on expiry (0004); cold-start items are found by keyword and cold-start users get popularity recs (tested); HNSW write/rebuild cost documented (0001).

## Limitations

- **The Postgres and Redis code paths were not run during development**: no Docker, Postgres or Redis was available on the build machine. They are covered by contract tests (`internal/store`, `internal/signals`) that run against the in-memory implementations always and against real services when `FINDIT_TEST_DATABASE_URL` / `FINDIT_TEST_REDIS_URL` are set (CI does this with service containers). Treat the Postgres SQL, the schema and `docker-compose.yml` as unverified until CI or a first `docker compose up` passes. All measured numbers come from the in-memory store.
- The embedder is a deterministic hash embedder, not a semantic model (ADR 0002).
- The judged set is synthetic and self-referential (see Evaluation).
- Synthetic data only; no real catalog or traffic. Personalization weight is hand-set, not tuned.
- Snapshot depth is 200 results; no auth, rate limiting or per-tenant isolation.
- The in-memory vector search is brute force and will not scale beyond tens of thousands of items.

## What I would do next

- Run the compose stack and CI, fix whatever the real Postgres/pgvector path turns up, and measure HNSW build time and recall vs `ef_search`.
- Plug in a real embedding model behind `embed.Embedder` and re-run the evaluation; add weighted RRF if hybrid still trails keyword.
- Human-judge a small query sample to check how optimistic the synthetic labels are.
- Tune the personalization weight; add interleaving or click-based online metrics.
- Incremental vector index maintenance (embed on write) instead of the batch job only.

## Tests

`make test` (Go with `-race`, Python), `make lint` (go vet, gofmt, ruff, mypy). CI: `.github/workflows/ci.yml`.

## License

MIT
