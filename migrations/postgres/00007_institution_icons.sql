-- +goose Up
CREATE TABLE institution_icons (
    cache_key TEXT PRIMARY KEY,
    display_name TEXT NOT NULL DEFAULT '',
    domain TEXT,
    content_type TEXT NOT NULL,
    data_base64 TEXT NOT NULL,
    brand_color TEXT,
    source TEXT NOT NULL DEFAULT 'domain',
    fetched_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);

ALTER TABLE provider_connections ADD COLUMN institution_id TEXT;
ALTER TABLE provider_connections ADD COLUMN institution_domain TEXT;
ALTER TABLE provider_connections ADD COLUMN icon_key TEXT;
ALTER TABLE provider_connections ADD COLUMN brand_color TEXT;

ALTER TABLE accounts ADD COLUMN institution_name TEXT;
ALTER TABLE accounts ADD COLUMN institution_domain TEXT;
ALTER TABLE accounts ADD COLUMN icon_key TEXT;
ALTER TABLE accounts ADD COLUMN brand_color TEXT;

-- +goose Down
DROP TABLE IF EXISTS institution_icons;
ALTER TABLE accounts DROP COLUMN IF EXISTS brand_color;
ALTER TABLE accounts DROP COLUMN IF EXISTS icon_key;
ALTER TABLE accounts DROP COLUMN IF EXISTS institution_domain;
ALTER TABLE accounts DROP COLUMN IF EXISTS institution_name;
ALTER TABLE provider_connections DROP COLUMN IF EXISTS brand_color;
ALTER TABLE provider_connections DROP COLUMN IF EXISTS icon_key;
ALTER TABLE provider_connections DROP COLUMN IF EXISTS institution_domain;
ALTER TABLE provider_connections DROP COLUMN IF EXISTS institution_id;
