-- 000027: Guest QR Table Ordering slice.
--
-- Seeds the guest_qr_order store feature (disabled by default) and creates
-- table_qr_tokens, guest_order_requests, guest_order_request_items, and
-- guest_bill_requests.

INSERT INTO store_features (key, enabled)
VALUES ('guest_qr_order', FALSE)
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS table_qr_tokens (
    table_id UUID PRIMARY KEY REFERENCES tables(id) ON DELETE CASCADE,
    token TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    rotated_by_staff_id UUID NULL REFERENCES staff_identities(id)
);

-- Backfill opaque 16-char tokens for any pre-existing tables. gen_random_uuid()
-- is CSPRNG-backed (random() is not), so backfilled tokens are not guessable.
INSERT INTO table_qr_tokens (table_id, token)
SELECT id, substr(md5(gen_random_uuid()::text), 1, 16)
FROM tables
ON CONFLICT (table_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS guest_order_requests (
    id UUID PRIMARY KEY,
    table_id UUID NOT NULL REFERENCES tables(id),
    client_request_id TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('PENDING', 'CONFIRMED', 'REJECTED')),
    estimated_total_vnd BIGINT NOT NULL CHECK (estimated_total_vnd >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ NULL,
    resolved_by_staff_id UUID NULL REFERENCES staff_identities(id),
    rejection_reason_code TEXT NULL CHECK (
        rejection_reason_code IS NULL OR
        rejection_reason_code IN ('GUEST_CHANGED_MIND', 'ITEM_UNAVAILABLE', 'WRONG_TABLE', 'OTHER')
    ),
    rejection_note TEXT NULL,
    service_session_id UUID NULL REFERENCES service_sessions(id),
    order_id UUID NULL REFERENCES orders(id),
    CONSTRAINT uq_guest_order_table_client_req UNIQUE (table_id, client_request_id)
);

CREATE INDEX IF NOT EXISTS idx_guest_order_requests_table_state
    ON guest_order_requests (table_id, state, created_at);

CREATE INDEX IF NOT EXISTS idx_guest_order_requests_pending
    ON guest_order_requests (created_at)
    WHERE state = 'PENDING';

CREATE TABLE IF NOT EXISTS guest_order_request_items (
    id UUID PRIMARY KEY,
    guest_order_request_id UUID NOT NULL REFERENCES guest_order_requests(id) ON DELETE CASCADE,
    position INT NOT NULL,
    menu_item_id UUID NOT NULL,
    item_name_snapshot TEXT NOT NULL,
    size_id UUID NULL,
    size_name_snapshot TEXT NULL,
    modifier_option_ids UUID[] NOT NULL DEFAULT '{}',
    modifier_summary_snapshot JSONB NOT NULL DEFAULT '[]'::jsonb,
    quantity INT NOT NULL CHECK (quantity BETWEEN 1 AND 20),
    unit_price_vnd BIGINT NOT NULL CHECK (unit_price_vnd > 0),
    line_total_vnd BIGINT NOT NULL CHECK (line_total_vnd > 0),
    preparation_note TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_guest_order_request_items_req
    ON guest_order_request_items (guest_order_request_id, position);

CREATE TABLE IF NOT EXISTS guest_bill_requests (
    id UUID PRIMARY KEY,
    table_id UUID NOT NULL REFERENCES tables(id),
    state TEXT NOT NULL CHECK (state IN ('OPEN', 'ACKNOWLEDGED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    acknowledged_at TIMESTAMPTZ NULL,
    acknowledged_by_staff_id UUID NULL REFERENCES staff_identities(id)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_guest_bill_requests_open_table
    ON guest_bill_requests (table_id)
    WHERE state = 'OPEN';
