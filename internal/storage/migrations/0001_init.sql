-- Initial schema. Money is integer cents; timestamps are ISO-8601 UTC text.

CREATE TABLE listing (
    source        TEXT    NOT NULL,
    external_id   TEXT    NOT NULL,
    title         TEXT    NOT NULL,
    url           TEXT    NOT NULL,
    price_cents   INTEGER,
    seller_id     TEXT,
    data          TEXT    NOT NULL DEFAULT '{}',
    first_seen_at TEXT    NOT NULL,
    last_seen_at  TEXT    NOT NULL,
    gone_at       TEXT,
    PRIMARY KEY (source, external_id)
) STRICT;

-- seeded_at stays NULL until the first collection of the search finishes:
-- while NULL, everything is stored and nothing alerts.
CREATE TABLE search_state (
    product            TEXT NOT NULL,
    source             TEXT NOT NULL,
    term               TEXT NOT NULL,
    seeded_at          TEXT,
    last_radar_at      TEXT,
    last_full_sweep_at TEXT,
    PRIMARY KEY (product, source, term)
) STRICT;

-- One row per delivered alert; re-alerts add rows, so the latest row per
-- (source, external_id, product) is the reference for the next price drop.
CREATE TABLE alert_sent (
    id          INTEGER PRIMARY KEY,
    source      TEXT    NOT NULL,
    external_id TEXT    NOT NULL,
    product     TEXT    NOT NULL,
    price_cents INTEGER NOT NULL,
    seller_id   TEXT,
    sent_at     TEXT    NOT NULL
) STRICT;

CREATE INDEX alert_sent_listing ON alert_sent (source, external_id, product);
CREATE INDEX alert_sent_seller ON alert_sent (product, seller_id, sent_at);

CREATE TABLE host_state (
    host          TEXT    PRIMARY KEY,
    tier          TEXT    NOT NULL DEFAULT 'http' CHECK (tier IN ('http', 'browser')),
    interval_ms   INTEGER NOT NULL,
    last_status   INTEGER,
    blocked_until TEXT,
    updated_at    TEXT    NOT NULL
) STRICT;
