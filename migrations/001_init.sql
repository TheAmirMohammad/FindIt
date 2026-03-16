CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS items (
    id          text PRIMARY KEY,
    title       text NOT NULL,
    description text NOT NULL,
    category    text NOT NULL,
    brand       text NOT NULL,
    price_cents integer NOT NULL CHECK (price_cents >= 0),
    in_stock    boolean NOT NULL,
    created_at  timestamptz NOT NULL,
    -- tokens normalised by the Go service (same tokenizer/stemmer as the in-memory
    -- store and the embedder); FTS uses the 'simple' config so nothing is stemmed twice.
    title_norm  text NOT NULL,
    desc_norm   text NOT NULL,
    tsv         tsvector GENERATED ALWAYS AS (
                  setweight(to_tsvector('simple', title_norm), 'A') ||
                  setweight(to_tsvector('simple', desc_norm), 'B')) STORED,
    embedding   vector(256)            -- NULL until the batch job has run (cold start)
);

CREATE INDEX IF NOT EXISTS items_tsv_gin ON items USING gin (tsv);
CREATE INDEX IF NOT EXISTS items_embedding_hnsw ON items USING hnsw (embedding vector_cosine_ops);
CREATE INDEX IF NOT EXISTS items_category ON items (category);
CREATE INDEX IF NOT EXISTS items_no_embedding ON items (id) WHERE embedding IS NULL;

-- co-view counts, stored in both directions so lookups are a single index scan
CREATE TABLE IF NOT EXISTS coview (
    a text NOT NULL,
    b text NOT NULL,
    n integer NOT NULL DEFAULT 1,
    PRIMARY KEY (a, b)
);
CREATE INDEX IF NOT EXISTS coview_a_n ON coview (a, n DESC);

CREATE TABLE IF NOT EXISTS item_stats (
    item  text PRIMARY KEY,
    views bigint NOT NULL DEFAULT 0
);
