-- Seed demonstrasi dimuat otomatis sesudah skema dan sharding dibuat.
-- Prefix demo- memisahkan data ini dari data uji benchmark di README.

INSERT INTO events (event_id, title, venue, starts_at)
SELECT md5('demo-event-' || n::text)::uuid,
       'Acara Demo ' || n::text,
       'Venue ' || n::text,
       TIMESTAMPTZ '2027-01-01 18:00:00+00' + (n - 1) * INTERVAL '7 days'
FROM generate_series(1, 3) AS series(n);

INSERT INTO ticket_types (ticket_type_id, event_id, name, price, capacity)
SELECT md5('demo-ticket-' || event_no::text || '-' || tier_no::text)::uuid,
       md5('demo-event-' || event_no::text)::uuid,
       CASE tier_no WHEN 1 THEN 'Reguler' ELSE 'VIP' END,
       CASE tier_no WHEN 1 THEN 75000.00 ELSE 150000.00 END,
       CASE tier_no WHEN 1 THEN 250 ELSE 100 END
FROM generate_series(1, 3) AS events(event_no)
CROSS JOIN generate_series(1, 2) AS tiers(tier_no);

INSERT INTO customers (customer_id, full_name, email, created_at)
SELECT md5('demo-customer-' || n::text)::uuid,
       'Pelanggan Demo ' || n::text,
       'demo-customer-' || n::text || '@example.test',
       TIMESTAMPTZ '2025-01-01 00:00:00+00' + n * INTERVAL '1 minute'
FROM generate_series(1, 100) AS series(n);

INSERT INTO bookings (customer_id, booking_id, status, created_at)
SELECT md5('demo-customer-' || customer_no::text)::uuid,
       md5(md5('demo-customer-' || customer_no::text)::uuid::text
           || '-booking-' || booking_no::text)::uuid,
       CASE booking_no WHEN 1 THEN 'paid' ELSE 'pending' END,
       TIMESTAMPTZ '2025-02-01 00:00:00+00'
           + (customer_no * 2 + booking_no) * INTERVAL '1 minute'
FROM generate_series(1, 100) AS customers(customer_no)
CROSS JOIN generate_series(1, 2) AS bookings(booking_no);

INSERT INTO booking_items (
    customer_id, booking_id, ticket_type_id, quantity, unit_price
)
SELECT md5('demo-customer-' || customer_no::text)::uuid,
       md5(md5('demo-customer-' || customer_no::text)::uuid::text
           || '-booking-' || booking_no::text)::uuid,
       md5('demo-ticket-' || (((customer_no - 1) % 3) + 1)::text
           || '-' || booking_no::text)::uuid,
       1,
       CASE booking_no WHEN 1 THEN 75000.00 ELSE 150000.00 END
FROM generate_series(1, 100) AS customers(customer_no)
CROSS JOIN generate_series(1, 2) AS bookings(booking_no);

INSERT INTO payments (
    customer_id, payment_id, booking_id, amount, status, provider_reference, created_at
)
SELECT b.customer_id,
       md5('demo-payment-' || b.booking_id::text)::uuid,
       b.booking_id,
       SUM(i.unit_price * i.quantity),
       CASE b.status WHEN 'paid' THEN 'succeeded' ELSE 'pending' END,
       'demo-provider-' || b.booking_id::text,
       b.created_at
FROM bookings AS b
JOIN booking_items AS i
  ON i.customer_id = b.customer_id
 AND i.booking_id = b.booking_id
GROUP BY b.customer_id, b.booking_id, b.status, b.created_at;

ANALYZE customers;
ANALYZE bookings;
ANALYZE booking_items;
ANALYZE payments;
