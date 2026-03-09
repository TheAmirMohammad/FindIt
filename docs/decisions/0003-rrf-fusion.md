# 3. Reciprocal Rank Fusion, not score blending

Date: 2026-11-18
Status: Accepted

## Context

BM25-like scores are unbounded and corpus dependent; cosine similarity is in [-1,1]. Adding or weighting them directly is meaningless and drifts when the corpus changes.

## Decision

Fuse by rank: score = sum over retrievers of 1/(60 + rank). Top 100 candidates per retriever, equal weights. Personalization is a separate additive term (ADR 0005) so explain can show each signal.

## Consequences

Scale-free and parameter-light, and trivial to explain. It discards score magnitude: a keyword result that is far ahead of the rest gets no extra credit. The evaluation shows the cost: on this synthetic set hybrid is below keyword+rewrite because the weak vector ranking dilutes a strong keyword ranking.
