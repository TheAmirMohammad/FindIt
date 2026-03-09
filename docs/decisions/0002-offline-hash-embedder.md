# 2. Offline hash embedder behind an interface

Date: 2026-11-18
Status: Accepted

## Context

The project must run offline and model calls must sit behind an interface. Downloading a transformer model makes CI and docker compose depend on the network and a large artifact.

## Decision

embed.Embedder is the interface. The shipped implementation is feature hashing of stemmed words plus character trigrams into 256 dims, L2-normalised. It is deterministic and implemented identically in Go (query side) and Python (batch job); testdata/golden_embeddings.json is checked by both test suites so the two cannot drift.

## Consequences

It is lexical, not semantic: it tolerates typos and word-form variants but does not know that sofa and couch are related. Synonyms are therefore handled by the rewriter (ADR 0006). Evaluation numbers must be read in that light: they say nothing about a real embedding model. Swapping in a real model means changing both the job and the query-side Embedder, the vector(256) column, and re-embedding everything.
