import json
import math
from pathlib import Path

from findit_embed.embedder import DIM, HashEmbedder, stem, tokens
from findit_embed.job import literal

GOLDEN = Path(__file__).resolve().parents[2] / "testdata" / "golden_embeddings.json"


def test_matches_go_golden_vectors() -> None:
    cases = json.loads(GOLDEN.read_text())
    assert cases
    e = HashEmbedder()
    for c in cases:
        got = e.embed(c["text"])
        assert len(got) == DIM
        assert all(abs(a - b) < 1e-6 for a, b in zip(got, c["vector"], strict=True)), c["text"]


def test_unit_norm_and_empty() -> None:
    e = HashEmbedder()
    assert math.isclose(sum(x * x for x in e.embed("red velvet sofa")), 1.0, rel_tol=1e-9)
    assert not any(e.embed(""))


def test_tokens_stem() -> None:
    assert [stem(t) for t in tokens("Red LAMPS, batteries & glasses (2-pack)")] == [
        "red",
        "lamp",
        "battery",
        "glass",
        "2",
        "pack",
    ]


def test_literal() -> None:
    assert literal([0.5, -1.0]) == "[0.5,-1]"
