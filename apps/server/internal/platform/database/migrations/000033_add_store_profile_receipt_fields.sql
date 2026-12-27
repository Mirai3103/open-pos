-- 000033: Store Profile receipt customization fields (Operational Printing Spec 2).

ALTER TABLE store_profile
    ADD COLUMN IF NOT EXISTS wifi_info TEXT NOT NULL DEFAULT ''
        CHECK (char_length(wifi_info) <= 120),
    ADD COLUMN IF NOT EXISTS receipt_footer TEXT NOT NULL DEFAULT ''
        CHECK (char_length(receipt_footer) <= 200);
