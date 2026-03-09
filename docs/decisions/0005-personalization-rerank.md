# 5. Light personalization as a bounded re-rank

Date: 2026-11-18
Status: Accepted

## Context

Strong personalization risks filter bubbles and breaks for new users.

## Decision

Redis keeps each user's recent interactions (capped list; view=1, click=2, purchase=4, with recency decay). The re-rank adds 0.03 x cosine similarity between the candidate and the user's weighted profile vector to the fused score. No history means the term is zero.

## Consequences

Cold-start users get unpersonalized results with no special casing; the boost cannot push irrelevant items to the top because it only reorders the retrieved candidates. The weight 0.03 was picked by hand against the RRF scale (max about 0.033 per signal), not tuned.
