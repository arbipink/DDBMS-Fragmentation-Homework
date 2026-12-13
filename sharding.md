# Keputusan desain database dan sharding

Dokumen ini menjelaskan skema dan keputusan distribusi data pada lingkungan pengajaran Citus/PostgreSQL dengan **1 coordinator dan 3 worker**. Definisi skema ada di `init/01-ticketing.sql`; data demo ada di `init/02-seed.sql`. Petunjuk menjalankan cluster tersedia di [readme.MD](readme.MD), sedangkan alur aplikasi ada di [API.md](API.md).

## Topologi dan keputusan desain

- Semua node memakai image `citusdata/citus:12.1.6` agar versi Citus konsisten. Coordinator memuat `shared_preload_libraries=citus` dan menjadi endpoint untuk aplikasi/klien.
- Tabel transaksi `customers`, `bookings`, `booking_items`, dan `payments` didistribusikan dengan hash `customer_id`.
- Tabel transaksi ditempatkan bersama (`colocate`) pada shard pelanggan yang sama. Jumlah shard untuk `customers` adalah **3**; tabel transaksi lain mengikuti colocation tersebut. Dengan tiga worker dan replication factor default `1`, tiap worker mendapat satu shard untuk rentang hash berbeda.
- `events` dan `ticket_types` menjadi reference table karena merupakan katalog kecil yang dibaca lintas shard; salinannya tersedia pada semua worker.
- Volume data terpisah dipakai untuk coordinator dan tiap worker. Worker tidak mempublikasikan port ke host; port coordinator terikat pada `127.0.0.1`.
- Konfigurasi lab memakai `POSTGRES_HOST_AUTH_METHOD=trust` agar koneksi internal Citus antar-container berjalan tanpa konfigurasi kredensial tambahan. Password di `.env` **tidak melindungi koneksi TCP** pada mode ini. Pembatasan akses bergantung pada port coordinator yang hanya terikat ke loopback dan jaringan internal container. Ini hanya untuk lab lokal, bukan jaringan tepercaya atau produksi; gunakan autentikasi dan aturan `pg_hba.conf` yang sesuai untuk deployment lain.

## Seed data

Pada inisialisasi volume kosong, script init memuat data demo sintetik: 3 acara, 6 jenis tiket, 100 pelanggan, 200 booking, 200 item booking, dan 200 pembayaran. Seed menghubungkan tabel-tabel dengan kunci yang valid.

Seed tidak dijalankan ulang pada volume yang sudah ada. Menghapus volume dengan `podman compose down -v` menghapus seluruh data; startup berikutnya menjalankan ulang script inisialisasi. Lihat instruksi operasional di [readme.MD](readme.MD).

Periksa jumlah row dari coordinator:

```sql
SELECT 'events' AS table_name, count(*) FROM events
UNION ALL SELECT 'ticket_types', count(*) FROM ticket_types
UNION ALL SELECT 'customers', count(*) FROM customers
UNION ALL SELECT 'bookings', count(*) FROM bookings
UNION ALL SELECT 'booking_items', count(*) FROM booking_items
UNION ALL SELECT 'payments', count(*) FROM payments;
```

## Alasan teknis distribusi data

### Kunci shard: `customer_id`

Booking, item, dan pembayaran secara alami dimiliki pelanggan. `customer_id` dipilih sebagai kunci hash karena:

- Query umum seperti riwayat booking/pembayaran dapat menyertakan `customer_id`, sehingga Citus dapat melakukan shard pruning dan mengarahkan query ke shard yang relevan.
- Kolom tersebut memiliki banyak nilai dan umumnya tersebar merata. Hash menghindari kebutuhan aplikasi menentukan rentang ID atau lokasi worker.
- Semua tabel transaksi membawa kolom yang sama sehingga relasi dan query dapat menggunakan kunci shard yang sama.

Trade-off: laporan global tanpa filter pelanggan biasanya membaca beberapa shard. Pelanggan dengan volume transaksi yang jauh lebih tinggi dapat menjadi hotspot. Kunci ini dipilih untuk pola akses per pelanggan, bukan untuk mengoptimalkan semua jenis laporan.

### Colocation tabel transaksi

`bookings`, `booking_items`, dan `payments` memakai `customer_id` dan ditempatkan bersama (`colocate_with => 'customers'`). Shard dengan rentang hash yang sama berada pada worker yang sama di seluruh tabel. Join dan transaksi untuk pelanggan tersebut dapat dikerjakan lokal pada shard tanpa memindahkan baris antar-worker. Kunci utama komposit memasukkan `customer_id`, sesuai batasan keunikan dan relasi tabel terdistribusi Citus.

### Reference table: `events` dan `ticket_types`

Katalog acara dan jenis tiket diasumsikan lebih kecil daripada data transaksi, tetapi dibutuhkan saat membaca data dari pelanggan mana pun. Reference table menyalin katalog ke setiap worker, sehingga join tidak perlu mengambil data dari worker lain dan foreign key ke katalog dapat divalidasi. Konsekuensinya, perubahan katalog direplikasi ke worker; pola ini cocok untuk tabel kecil yang sering dibaca dan relatif jarang berubah.

### Shard bukan replika

Cluster memakai **3 shard untuk setiap tabel terdistribusi**, bukan tiga salinan data transaksi. `citus.shard_replication_factor` menggunakan nilai default `1`, sehingga setiap shard transaksi hanya memiliki satu placement. Dengan tiga worker, satu shard dari tiap tabel operasional ditempatkan pada tiap worker; tabel colocated berbagi penempatan rentang hash yang sama. Worker yang gagal tidak otomatis memiliki replika shard transaksi untuk mengambil alih.

`events` dan `ticket_types` adalah pengecualian: sebagai reference table, keduanya direplikasi ke seluruh worker. Ini replikasi katalog, bukan HA untuk shard transaksi. Periksa faktor replikasi dari coordinator:

```sql
SHOW citus.shard_replication_factor;
```

## ERD

```mermaid
erDiagram
    CUSTOMERS ||--o{ BOOKINGS : membuat
    BOOKINGS ||--o{ BOOKING_ITEMS : berisi
    TICKET_TYPES ||--o{ BOOKING_ITEMS : dipilih
    BOOKINGS ||--o{ PAYMENTS : dibayar_dengan
    EVENTS ||--o{ TICKET_TYPES : menawarkan

    CUSTOMERS {
        UUID customer_id PK
        TEXT full_name
        TEXT email
        TIMESTAMPTZ created_at
    }
    EVENTS {
        UUID event_id PK
        TEXT title
        TEXT venue
        TIMESTAMPTZ starts_at
    }
    TICKET_TYPES {
        UUID ticket_type_id PK
        UUID event_id FK
        TEXT name
        NUMERIC price
        INTEGER capacity
    }
    BOOKINGS {
        UUID customer_id PK, FK
        UUID booking_id PK
        TEXT status
        TIMESTAMPTZ created_at
    }
    BOOKING_ITEMS {
        UUID customer_id PK, FK
        UUID booking_id PK, FK
        UUID ticket_type_id PK, FK
        INTEGER quantity
        NUMERIC unit_price
    }
    PAYMENTS {
        UUID customer_id PK, FK
        UUID payment_id PK
        UUID booking_id FK
        NUMERIC amount
        TEXT status
        TEXT provider_reference
        TIMESTAMPTZ created_at
    }
```

Primary key `bookings` adalah `(customer_id, booking_id)`. `booking_items` memakai `(customer_id, booking_id, ticket_type_id)`, sedangkan `payments` memakai `(customer_id, payment_id)`.

## Visualisasi sharding Citus

Tiap tabel operasional di-hash pada `customer_id` dan terdiri dari tiga shard. Rentang hash dan ID shard aktual ditentukan Citus; ilustrasi ini bersifat konseptual.

```mermaid
flowchart TD
    APP[Klien aplikasi] --> COORD[Coordinator router metadata]

    COORD -->|hash customer_id: shard 1| W1
    COORD -->|hash customer_id: shard 2| W2
    COORD -->|hash customer_id: shard 3| W3

    subgraph CLUSTER[Cluster Citus]
        subgraph WORKER1[Worker 1]
            W1[Shard group 1: customers / bookings / items / payments]
            R1[(events + ticket_types replicas)]
        end
        subgraph WORKER2[Worker 2]
            W2[Shard group 2: customers / bookings / items / payments]
            R2[(events + ticket_types replicas)]
        end
        subgraph WORKER3[Worker 3]
            W3[Shard group 3: customers / bookings / items / payments]
            R3[(events + ticket_types replicas)]
        end
    end

    COORD -. replikasi reference table .-> R1
    COORD -. replikasi reference table .-> R2
    COORD -. replikasi reference table .-> R3
```
