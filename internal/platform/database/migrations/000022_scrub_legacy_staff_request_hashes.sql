-- 000022: Scrub legacy staff request hashes (BA-6, ADR-070).
-- Before BA-6 the five staff commands stored sha256(action + ":" + request body)
-- in idempotency_keys.request_hash, and the body held the acting Manager's PIN
-- (and the new PIN for create and reset). An unsalted hash over a 4 to 8 digit
-- PIN can be brute-forced in seconds, so overwrite them. A retry of a request
-- claimed under the old scheme now returns REQUEST_CONFLICT, which BA-6 already
-- accepts; the stored response_code and response_body carry no PIN and stay.
UPDATE idempotency_keys
SET request_hash = 'scrubbed-ba6'
WHERE action IN ('staff.create', 'staff.update', 'staff.set_enabled', 'staff.replace_roles', 'staff.reset_pin')
  AND request_hash <> 'scrubbed-ba6';
