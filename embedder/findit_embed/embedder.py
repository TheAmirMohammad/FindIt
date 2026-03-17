"""Offline feature-hashing embedder. Must stay byte-for-byte equivalent to
internal/embed/embed.go and internal/textnorm (guarded by testdata/golden_embeddings.json).

Swapping in a real model (e.g. sentence-transformers) means changing BOTH this job and the
Go query-side Embedder, and bumping the vector dimension in the schema (ADR 0002).
"""

from __future__ import annotations

import math
import re
from typing import Protocol

DIM = 256
_FNV_OFFSET = 14695981039346656037
_FNV_PRIME = 1099511628211
_MASK = (1 << 64) - 1


class Embedder(Protocol):
    def embed(self, text: str) -> list[float]: ...


def tokens(s: str) -> list[str]:
    # Go: split on anything that is not a letter or digit after lowercasing.
    return [t for t in re.split(r"[\W_]+", s.lower()) if t]


def stem(w: str) -> str:
    n = len(w)
    if n > 4 and w.endswith("ies"):
        return w[: n - 3] + "y"
    if n > 4 and w.endswith(("sses", "ches", "shes", "xes")):
        return w[: n - 2]
    if n > 3 and w.endswith("s") and not w.endswith(("ss", "us")):
        return w[: n - 1]
    return w


def _fnv64(s: str) -> int:
    h = _FNV_OFFSET
    for b in s.encode("utf-8"):
        h ^= b
        h = (h * _FNV_PRIME) & _MASK
    return h


class HashEmbedder:
    def embed(self, text: str) -> list[float]:
        v = [0.0] * DIM

        def add(key: str, w: float) -> None:
            h = _fnv64(key)
            sign = -1.0 if (h >> 32) & 1 else 1.0
            v[h % DIM] += sign * w

        for t in (stem(x) for x in tokens(text)):
            add("w:" + t, 1.0)
            padded = "^" + t + "$"
            for i in range(len(padded) - 2):
                add("c:" + padded[i : i + 3], 0.35)
        n = math.sqrt(sum(x * x for x in v))
        if n == 0:
            return v
        return [x / n for x in v]
