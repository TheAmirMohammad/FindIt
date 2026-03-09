# 6. Rule-based query rewriter

Date: 2026-11-18
Status: Accepted

## Context

Users mistype, use synonyms and put constraints in the query text (under 50).

## Decision

Before retrieval: typo correction against the catalog's own vocabulary (edit distance 1 for short words, 2 for length 7+), curated synonym groups, price/stock phrases turned into filters, stopword removal. Every rewrite is recorded in notes and shown by /debug/explain. rewrite=false disables it.

## Consequences

Predictable and debuggable, no model needed; coverage is limited to the curated list. Typo correction is the largest single gain in the evaluation (typo queries Recall@10 0.00 to 1.00).
