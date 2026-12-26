-- 000032: Preparation Stations (BA-3) and kitchen ticket / cup label print routing.

INSERT INTO store_features (key, enabled)
VALUES
    ('preparation_stations', FALSE),
    ('kitchen_ticket_printing', FALSE),
    ('cup_label_printing', FALSE)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS preparation_stations (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    name TEXT NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 60),
    display_order INT NOT NULL DEFAULT 0 CHECK (display_order BETWEEN 0 AND 9999),
    retired_at TIMESTAMPTZ NULL,
    retirement_reason TEXT NULL,
    retirement_note TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_preparation_stations_retirement CHECK (
        (retired_at IS NULL AND retirement_reason IS NULL AND retirement_note IS NULL)
        OR (retired_at IS NOT NULL AND retirement_reason IS NOT NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_preparation_stations_active_name
    ON preparation_stations (lower(btrim(name)))
    WHERE retired_at IS NULL;

ALTER TABLE menu_categories
    ADD COLUMN IF NOT EXISTS preparation_station_id UUID NULL REFERENCES preparation_stations(id),
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS idx_menu_categories_station
    ON menu_categories (preparation_station_id)
    WHERE preparation_station_id IS NOT NULL;

ALTER TABLE committed_items
    ADD COLUMN IF NOT EXISTS station_name TEXT NULL,
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;

ALTER TABLE preparation_units
    ADD COLUMN IF NOT EXISTS station_name TEXT NULL,
    ADD COLUMN IF NOT EXISTS skip_kitchen_ticket BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS print_label BOOLEAN NOT NULL DEFAULT TRUE;
