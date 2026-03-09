# 1. One Postgres for full-text and vector search

Date: 2026-11-18
Status: Accepted

## Context

Hybrid search needs a keyword index and a vector index. A separate search engine (Elasticsearch/OpenSearch) plus a vector DB means three stores to run, sync and fail.

## Decision

Keep items, a GIN-indexed tsvector and an HNSW-indexed pgvector column in one Postgres table (migrations/001_init.sql). The Go service runs the two queries concurrently and fuses in the application. Filters (category, price, stock) are applied inside each retriever so top-N is never filtered down to nothing afterwards.

## Consequences

One transactional source of truth, no sync lag between text and vector columns. Postgres FTS has no BM25 (ts_rank_cd is used), so keyword scoring is weaker than a dedicated engine. HNSW maintenance cost: every insert/update touches the graph; the batch job embeds in transactions of 500 and re-embedding the whole catalog means an index rebuild. Not measured here (no Postgres available to the author while building); the in-memory store used for measurements is brute force.
