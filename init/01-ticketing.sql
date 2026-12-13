CREATE EXTENSION IF NOT EXISTS citus;

-- Daftarkan tiga worker agar tabel terdistribusi dapat ditempatkan di masing-masing shard.
SELECT citus_add_node('worker1', 5432);
SELECT citus_add_node('worker2', 5432);
SELECT citus_add_node('worker3', 5432);

-- Data katalog relatif kecil dan sering dibaca bersama; jadikan tabel referensi
-- agar salinannya tersedia pada setiap worker.
CREATE TABLE events (
    event_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    title TEXT NOT NULL,
    venue TEXT NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE ticket_types (
    ticket_type_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id UUID NOT NULL,
    name TEXT NOT NULL,
    price NUMERIC(12, 2) NOT NULL CHECK (price >= 0),
    capacity INTEGER NOT NULL CHECK (capacity > 0)
);

-- Data operasional dipartisi berdasarkan pelanggan. Pembacaan/pemesanan milik
-- seorang pelanggan akan berada pada shard yang sama.
CREATE TABLE customers (
    customer_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name TEXT NOT NULL,
    email TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE bookings (
    customer_id UUID NOT NULL,
    booking_id UUID NOT NULL DEFAULT gen_random_uuid(),
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'paid', 'cancelled')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (customer_id, booking_id)
);

CREATE TABLE booking_items (
    customer_id UUID NOT NULL,
    booking_id UUID NOT NULL,
    ticket_type_id UUID NOT NULL,
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    unit_price NUMERIC(12, 2) NOT NULL CHECK (unit_price >= 0),
    PRIMARY KEY (customer_id, booking_id, ticket_type_id)
);

CREATE TABLE payments (
    customer_id UUID NOT NULL,
    payment_id UUID NOT NULL DEFAULT gen_random_uuid(),
    booking_id UUID NOT NULL,
    amount NUMERIC(12, 2) NOT NULL CHECK (amount >= 0),
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'succeeded', 'failed', 'refunded')),
    provider_reference TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (customer_id, payment_id)
);

SELECT create_reference_table('events');
SELECT create_reference_table('ticket_types');
SELECT create_distributed_table('customers', 'customer_id', shard_count => 3);
SELECT create_distributed_table('bookings', 'customer_id', colocate_with => 'customers');
SELECT create_distributed_table('booking_items', 'customer_id', colocate_with => 'customers');
SELECT create_distributed_table('payments', 'customer_id', colocate_with => 'customers');

-- Tambahkan relasi setelah tabel didistribusikan agar Citus dapat memvalidasi
-- distribusi/colocation kunci shard untuk setiap foreign key.
ALTER TABLE ticket_types
    ADD CONSTRAINT ticket_types_event_fk
    FOREIGN KEY (event_id) REFERENCES events (event_id);

ALTER TABLE bookings
    ADD CONSTRAINT bookings_customer_fk
    FOREIGN KEY (customer_id) REFERENCES customers (customer_id);

ALTER TABLE booking_items
    ADD CONSTRAINT booking_items_booking_fk
    FOREIGN KEY (customer_id, booking_id)
    REFERENCES bookings (customer_id, booking_id);

ALTER TABLE booking_items
    ADD CONSTRAINT booking_items_ticket_type_fk
    FOREIGN KEY (ticket_type_id) REFERENCES ticket_types (ticket_type_id);

ALTER TABLE payments
    ADD CONSTRAINT payments_booking_fk
    FOREIGN KEY (customer_id, booking_id)
    REFERENCES bookings (customer_id, booking_id);

CREATE INDEX bookings_created_at_idx ON bookings (created_at);
CREATE INDEX booking_items_ticket_type_idx ON booking_items (ticket_type_id);
CREATE INDEX payments_booking_idx ON payments (customer_id, booking_id);
