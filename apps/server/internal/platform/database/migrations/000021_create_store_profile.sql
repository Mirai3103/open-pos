-- 000021: Store Profile and Transfer Reference (BA-2).
-- The cafe's single identity record, its optional VietQR Beneficiary, and a
-- per-Check code a bank transfer carries in its content.

CREATE TABLE IF NOT EXISTS store_profile (
    id SMALLINT PRIMARY KEY DEFAULT 1,
    store_name TEXT NOT NULL,
    address TEXT NOT NULL DEFAULT '',
    hotline TEXT NOT NULL DEFAULT '',
    transfer_prefix TEXT NOT NULL,
    vietqr_bank_bin TEXT,
    vietqr_account_number TEXT,
    vietqr_account_name TEXT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by_staff_identity_id UUID REFERENCES staff_identities(id) ON DELETE RESTRICT,
    CONSTRAINT store_profile_single_row CHECK (id = 1),
    CONSTRAINT store_profile_name_valid CHECK (char_length(store_name) BETWEEN 1 AND 80),
    CONSTRAINT store_profile_address_valid CHECK (char_length(address) <= 200),
    CONSTRAINT store_profile_hotline_valid CHECK (hotline ~ '^[0-9 .+-]{0,20}$'),
    CONSTRAINT store_profile_prefix_valid CHECK (transfer_prefix ~ '^[A-Z]{2,5}$'),
    CONSTRAINT store_profile_bin_valid CHECK (vietqr_bank_bin ~ '^[0-9]{6}$'),
    CONSTRAINT store_profile_account_number_valid
        CHECK (vietqr_account_number ~ '^[0-9A-Z]{6,19}$'),
    CONSTRAINT store_profile_account_name_valid
        CHECK (vietqr_account_name ~ '^[A-Z ]{2,50}$'),
    CONSTRAINT store_profile_vietqr_complete CHECK (
        num_nulls(vietqr_bank_bin, vietqr_account_number, vietqr_account_name) IN (0, 3))
);

INSERT INTO store_profile (id, store_name, transfer_prefix)
VALUES (1, 'The MAY Coffee', 'MAY')
ON CONFLICT (id) DO NOTHING;

-- The current prefix followed by 6 Crockford base32 characters. Bytes 0-5 of a
-- v4 UUID are fully random, and 256 is a multiple of 32, so each character is
-- unbiased. Uniqueness is the unique constraint's job; callers retry.
CREATE OR REPLACE FUNCTION generate_transfer_reference() RETURNS TEXT
LANGUAGE plpgsql VOLATILE AS $$
DECLARE
    alphabet CONSTANT TEXT := '0123456789ABCDEFGHJKMNPQRSTVWXYZ';
    random_bytes BYTEA := uuid_send(gen_random_uuid());
    prefix TEXT;
    code TEXT := '';
BEGIN
    SELECT transfer_prefix INTO prefix FROM store_profile WHERE id = 1;
    IF prefix IS NULL THEN
        RAISE EXCEPTION 'store_profile row is missing';
    END IF;
    FOR i IN 0..5 LOOP
        code := code || substr(alphabet, get_byte(random_bytes, i) % 32 + 1, 1);
    END LOOP;
    RETURN prefix || code;
END $$;

ALTER TABLE checks ADD COLUMN IF NOT EXISTS transfer_reference TEXT;
ALTER TABLE checks ADD CONSTRAINT check_transfer_reference_unique UNIQUE (transfer_reference);

-- Backfill one row at a time so a collision only redraws that row.
DO $$
DECLARE
    r RECORD;
BEGIN
    FOR r IN SELECT id FROM checks WHERE transfer_reference IS NULL LOOP
        LOOP
            BEGIN
                UPDATE checks SET transfer_reference = generate_transfer_reference()
                WHERE id = r.id;
                EXIT;
            EXCEPTION WHEN unique_violation THEN
                -- Draw again.
            END;
        END LOOP;
    END LOOP;
END $$;

ALTER TABLE checks
    ALTER COLUMN transfer_reference SET DEFAULT generate_transfer_reference(),
    ALTER COLUMN transfer_reference SET NOT NULL;
ALTER TABLE checks ADD CONSTRAINT check_transfer_reference_valid
    CHECK (transfer_reference ~ '^[A-Z]{2,5}[0-9A-HJKMNP-TV-Z]{6}$');
