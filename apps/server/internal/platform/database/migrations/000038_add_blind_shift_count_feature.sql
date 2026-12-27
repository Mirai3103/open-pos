-- 000038: Seed blind_shift_count Store Feature (default TRUE, preserving ADR-049).
INSERT INTO store_features (key, enabled)
VALUES ('blind_shift_count', TRUE)
ON CONFLICT (key) DO NOTHING;
