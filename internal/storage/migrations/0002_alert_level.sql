-- Dedup is per (listing, product, level): the same listing alerts once when
-- it enters a level and again when it reaches a higher one.
ALTER TABLE alert_sent ADD COLUMN level TEXT NOT NULL DEFAULT 'provisorio';

DROP INDEX alert_sent_listing;
CREATE INDEX alert_sent_listing ON alert_sent (source, external_id, product, level, sent_at);

DROP INDEX alert_sent_seller;
CREATE INDEX alert_sent_seller ON alert_sent (product, level, seller_id, sent_at);
