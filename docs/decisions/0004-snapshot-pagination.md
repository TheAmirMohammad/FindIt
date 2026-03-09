# 4. Pagination via ranked-list snapshots

Date: 2026-11-18
Status: Accepted

## Context

Rankings change between requests (new events, personalization, index updates). Offset pagination over a live query can repeat or skip items between pages.

## Decision

The first page ranks the top 200, stores the ordered list in Redis with a 60s TTL under an id, and returns cursor=id.offset. Later pages slice the snapshot. An expired snapshot returns HTTP 410 so the client re-runs the query instead of silently seeing a different ranking.

## Consequences

Stable, consistent pages inside the TTL; memory cost bounded by TTL x queries. Depth is capped at 200 results. The snapshot doubles as the short-lived result cache.
