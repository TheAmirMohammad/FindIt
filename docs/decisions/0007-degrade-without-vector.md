# 7. Degrade to keyword when the vector side fails

Date: 2026-11-18
Status: Accepted

## Context

Embedding or vector-query failures must not take search down.

## Decision

The two retrievers run concurrently; an error in the vector path (embedder or store) is logged, counted in findit_degraded_total{component="vector"}, and the response is built from keyword hits alone with degraded:["vector"] in the body. The same applies symmetrically to the keyword side; only when every requested retriever fails does the request return an error (ErrUnavailable).

## Consequences

Search stays available with lower recall. Covered by a test that injects an error into the memory store's vector path. Degraded results are not hidden from clients.
