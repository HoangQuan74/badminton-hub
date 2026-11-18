DROP TABLE IF EXISTS booking.booking_transitions;
DROP TABLE IF EXISTS booking.bookings;
DELETE FROM booking.court_occupancies WHERE kind = 'BOOKING';
