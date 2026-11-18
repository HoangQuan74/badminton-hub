DROP TABLE IF EXISTS booking.idempotency_keys;
DROP TABLE IF EXISTS booking.court_blocks;
DROP TABLE IF EXISTS booking.court_occupancies;
DROP SCHEMA IF EXISTS booking;
-- btree_gist is left installed; other schemas may depend on it.
