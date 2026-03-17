"""Embed every item that has no embedding yet (cold-start catch-up), in batches."""

from __future__ import annotations

import os
import time

import psycopg

from .embedder import Embedder, HashEmbedder


def literal(v: list[float]) -> str:
    return "[" + ",".join(f"{x:.8g}" for x in v) + "]"


def run(conn: psycopg.Connection, emb: Embedder, batch: int = 500) -> int:
    done = 0
    while True:
        rows = conn.execute(
            "SELECT id, title, description FROM items WHERE embedding IS NULL ORDER BY id LIMIT %s",
            (batch,),
        ).fetchall()
        if not rows:
            return done
        with conn.transaction():
            for id_, title, desc in rows:
                conn.execute(
                    "UPDATE items SET embedding = %s::vector WHERE id = %s",
                    (literal(emb.embed(f"{title} {desc}")), id_),
                )
        done += len(rows)


def main() -> None:
    url = os.environ.get("DATABASE_URL", "postgres://findit:findit@localhost:5432/findit")
    t = time.time()
    with psycopg.connect(url, autocommit=True) as conn:
        n = run(conn, HashEmbedder())
    print(f"embedded {n} items in {time.time() - t:.1f}s")
