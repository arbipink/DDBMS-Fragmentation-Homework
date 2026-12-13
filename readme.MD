# Cluster Citus — aplikasi pemesanan tiket

Contoh lingkungan pengajaran Citus/PostgreSQL dengan **1 coordinator dan 3 worker**. Inisialisasi pertama membuat database `ticketing`, mendaftarkan ketiga worker, membuat skema tiket, dan memuat seed data sintetik secara otomatis.

## Keputusan desain

- Semua node memakai image `citusdata/citus:12.1.6` supaya versi Citus konsisten. Coordinator menjalankan `shared_preload_libraries=citus` dan menjadi satu-satunya endpoint untuk aplikasi/klien.
- Tabel operasional `customers`, `bookings`, `booking_items`, dan `payments` didistribusikan dengan hash `customer_id`. Tabel turunan ditempatkan bersama (`colocate`) sehingga query/pemesanan seorang pelanggan tetap berada pada shard yang sama.
- Jumlah shard untuk tabel pelanggan ditetapkan **3**, dan tabel terkait mengikuti colocation tersebut. Dengan tiga worker dan replication factor bawaan 1, tiap worker mendapat satu shard untuk setiap tabel terdistribusi tersebut. Ini cocok untuk demonstrasi; jumlah shard bisa dinaikkan untuk beban yang lebih besar.
- `events` dan `ticket_types` dijadikan reference table karena merupakan katalog yang dibaca lintas shard dan diasumsikan relatif kecil. Salinannya tersedia di setiap worker.
- Volume terpisah menyimpan data coordinator dan setiap worker. Worker tidak mempublikasikan port ke host; port coordinator hanya terikat ke `127.0.0.1`.
- `POSTGRES_HOST_AUTH_METHOD=trust` dipakai agar koneksi internal Citus antar-container dapat berjalan tanpa konfigurasi kredensial tambahan. Dalam mode ini, password di `.env` **tidak melindungi koneksi TCP**; pembatasan akses mengandalkan port coordinator yang hanya terikat ke loopback dan jaringan internal container. Ini **hanya untuk pengembangan/lab lokal**. Jangan gunakan konfigurasi ini pada jaringan tepercaya maupun produksi; gunakan autentikasi dan aturan `pg_hba.conf` yang sesuai.

Skema awal berada di `init/01-ticketing.sql`; seed demo berada di `init/02-seed.sql`. Kedua script dijalankan otomatis secara berurutan hanya saat volume PostgreSQL masih kosong.

## Seed data otomatis

Setelah `podman compose up -d` pertama kali selesai, database berisi data demo sintetik: 3 acara, 6 jenis tiket, 100 pelanggan, 200 pemesanan, 200 item pemesanan, dan 200 pembayaran. Seed menghubungkan tabel-tabel tersebut dengan kunci yang valid, sehingga dapat langsung dipakai untuk mencoba query dan join.

Periksa jumlah row dari coordinator:

```sql
SELECT 'events' AS table_name, count(*) FROM events
UNION ALL SELECT 'ticket_types', count(*) FROM ticket_types
UNION ALL SELECT 'customers', count(*) FROM customers
UNION ALL SELECT 'bookings', count(*) FROM bookings
UNION ALL SELECT 'booking_items', count(*) FROM booking_items
UNION ALL SELECT 'payments', count(*) FROM payments;
```

Seed tidak dijalankan ulang pada volume yang sudah ada. Untuk menginisialisasi ulang dari keadaan kosong, gunakan `podman compose down -v` (menghapus permanen seluruh data database), lalu `podman compose up -d`.

## Alasan teknis distribusi data

### Kunci shard: `customer_id`

Pemesanan, item pemesanan, dan pembayaran adalah data transaksi yang secara alami dimiliki seorang pelanggan. `customer_id` dipilih sebagai kunci hash karena:

- Query umum seperti melihat riwayat pemesanan/pembayaran pelanggan dapat menyertakan `customer_id`, sehingga Citus dapat mengarahkan query ke shard yang relevan (shard pruning), bukan memindai semua worker.
- `customer_id` memiliki banyak nilai berbeda dan tersebar relatif merata untuk workload pelanggan yang biasa, sehingga cocok untuk membagi data. Hash juga tidak mengharuskan aplikasi menentukan rentang ID atau lokasi worker.
- Semua tabel transaksi membawa kolom tersebut; dengan demikian relasi dan query transaksi dapat menggunakan kunci shard yang sama.

Trade-off: laporan global tanpa filter pelanggan biasanya perlu membaca beberapa shard. Pelanggan yang menghasilkan transaksi jauh lebih banyak daripada yang lain juga dapat menjadi hotspot pada satu shard. Kunci ini dipilih untuk pola akses per pelanggan, bukan untuk mengoptimalkan setiap jenis laporan.

### Colocation tabel transaksi

`bookings`, `booking_items`, dan `payments` menggunakan `customer_id` serta ditempatkan bersama (`colocate_with => 'customers'`). Akibatnya, shard yang memiliki rentang hash pelanggan sama berada pada worker yang sama di semua tabel itu. Join/foreign key dengan `customer_id` dan `booking_id`, serta transaksi yang dibatasi pada pelanggan tersebut, dapat dikerjakan lokal pada worker tanpa memindahkan baris antar-worker. Kunci utama komposit memasukkan `customer_id`, sesuai batasan keunikan dan relasi pada tabel terdistribusi Citus.

### Reference table: `events` dan `ticket_types`

Katalog acara dan jenis tiket diasumsikan lebih kecil daripada data pemesanan, tetapi dibutuhkan saat membaca item dari pelanggan mana pun. Menjadikannya reference table menyalin data katalog ke setiap worker, sehingga join ke katalog tidak harus mengambil data dari worker lain dan foreign key ke katalog dapat divalidasi. Konsekuensinya, penulisan/perubahan katalog direplikasi ke worker; pola ini lebih sesuai untuk tabel kecil dengan banyak pembacaan daripada tabel besar atau sering berubah.

### Shard bukan replika

Konfigurasi ini memakai **3 shard untuk setiap tabel terdistribusi**, bukan tiga salinan data transaksi. `citus.shard_replication_factor` dibiarkan pada nilai bawaan Citus, yaitu `1`: setiap shard transaksi memiliki satu placement saja. Dengan tiga worker, satu shard dari tiap tabel operasional ditempatkan pada masing-masing worker; tabel transaksi yang colocated berbagi penempatan rentang hash yang sama. Jadi, worker gagal tidak otomatis memiliki replika shard transaksi untuk mengambil alih.

Pengecualiannya adalah `events` dan `ticket_types`: sebagai reference table, keduanya memang direplikasi ke seluruh worker. Ini replikasi untuk ketersediaan lokal katalog, bukan replikasi/HA bagi shard transaksi. Nilai faktor dapat diperiksa di coordinator setelah cluster hidup:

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

Kunci utama `bookings` adalah gabungan `(customer_id, booking_id)`. `booking_items` memakai `(customer_id, booking_id, ticket_type_id)`, sedangkan `payments` memakai `(customer_id, payment_id)`.

## Visualisasi sharding Citus

Setiap tabel operasional di-hash pada `customer_id` dan terdiri dari tiga shard. Tabel-tabel tersebut colocated, jadi shard untuk rentang hash yang sama berada pada worker yang sama. Nama/rentang shard di bawah bersifat konseptual; Citus menentukan ID dan batas hash aktual.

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

## Prasyarat

- Podman
- `podman compose` (provider Compose yang terpasang dan terkonfigurasi pada mesin)

## Menjalankan

Jalankan dari direktori proyek:

```sh
cp .env.example .env
podman compose up -d
```

Tunggu sampai semua service berstatus `Up`/`healthy`.
Perintah pertama kali mengunduh image; tunggu sampai health check worker dan coordinator selesai. Periksa statusnya:

```sh
podman compose ps
```
Semua service seharusnya berstatus `Up`/`healthy`. Jika port `5432` sudah dipakai, ubah `DB_PORT` di `.env` (misalnya menjadi `55432`) lalu jalankan kembali Compose.


Jalankan untuk membuat database dan seed data:

```sh
podman exec -i ddbms-fragmentation-homework-coordinator-1 psql -U postgres -d ticketing < ./init/01-ticketing.sql
podman exec -i ddbms-fragmentation-homework-coordinator-1 psql -U postgres -d ticketing < ./init/02-seed.sql
```

## Memeriksa cluster dan skema

Lihat worker aktif yang terdaftar:

```sh
podman compose exec coordinator psql -U postgres -d ticketing -c "SELECT * FROM citus_get_active_worker_nodes();"
```

Hasilnya menampilkan `worker1`, `worker2`, dan `worker3`. Untuk melihat tabel Citus:

```sh
podman compose exec coordinator psql -U postgres -d ticketing -c "SELECT * FROM citus_tables;"
```

Untuk membuka prompt SQL interaktif:

```sh
podman compose exec coordinator psql -U postgres -d ticketing
```

Dari aplikasi di host, koneksi diarahkan ke `localhost:<DB_PORT>` dengan database dan user yang ditentukan di `.env`.

## API Go

API memakai `net/http`, GORM, dan pola model-repository-service-handler. Semua query menuju coordinator Citus; Citus yang meneruskan query ke worker/shard terkait.

Prasyarat tambahan: Go 1.22 atau lebih baru. Setelah cluster database berjalan, jalankan API dari direktori proyek:

Pastikan `.env` berisi konfigurasi API dan database (`APP_PORT`, `DB_HOST`, `DB_PORT`, `DB_SSLMODE`, `POSTGRES_DB`, `POSTGRES_USER`, dan `POSTGRES_PASSWORD`). Jalankan API dari direktori proyek:

```sh
go mod tidy
go run .
```

API memuat `.env` saat startup; variabel environment yang sudah disetel di shell tetap diprioritaskan. API mendengarkan pada port yang ditentukan oleh `APP_PORT`.

### Endpoint

| Method | Endpoint | Keterangan |
| --- | --- | --- |
| `POST` | `/bookings` | Membuat pemesanan, item, dan pembayaran pending dalam satu transaksi database. |
| `GET` | `/customers/{customer_id}/bookings` | Query pemesanan milik satu pelanggan. Filter `customer_id` adalah kunci shard, sehingga Citus dapat melakukan shard pruning dan mengarahkan query ke shard yang relevan. |
| `GET` | `/bookings/summary` | Ringkasan total pemesanan dan jumlah berdasarkan status. Query agregasi global ini memerlukan scatter-gather lintas shard oleh Citus. |
| `GET` | `/events` | Daftar seluruh acara dari reference table. |
| `GET` | `/ticket-types` | Daftar jenis tiket; dapat difilter dengan `?event_id={event_id}`. |

Contoh request:

```sh
curl -X POST http://localhost:8080/bookings \
  -H 'Content-Type: application/json' \
  -d '{"customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","items":[{"ticket_type_id":"e12194b1-292c-4d6b-86a0-4001d3fc27db","quantity":2}]}'
curl http://localhost:8080/customers/387dc94c-8a19-2de1-70b3-414e3fdb4265/bookings
curl http://localhost:8080/bookings/summary
curl http://localhost:8080/events
curl 'http://localhost:8080/ticket-types?event_id=e12194b1-292c-4d6b-86a0-4001d3fc27db'
```

Semua respons sukses berupa JSON. Ringkasan pemesanan memiliki bentuk seperti `{"total":200,"paid":100,"pending":100,"cancelled":0}`. `POST /bookings` menerima `customer_id` UUID dan `items` berisi 1–50 objek dengan `ticket_type_id` UUID serta `quantity` positif. Satu jenis tiket hanya boleh muncul sekali. Respons sukses `201 Created` berisi booking berstatus `pending`; jumlah harga dihitung dari harga katalog saat transaksi berlangsung, bukan dari harga kiriman klien. Request tidak valid mengembalikan HTTP `400`; kegagalan query/penyimpanan mengembalikan HTTP `500` dengan pesan umum.

### Keamanan transaksi `POST /bookings`

Repository menjalankan pembuatan booking di dalam satu transaksi GORM (`db.Transaction`). Di dalam transaksi, API membaca harga tiket dari `ticket_types`, lalu menulis `bookings`, seluruh `booking_items`, dan satu `payments` berstatus `pending`. ID dibuat sebelum penulisan. Setiap error query/insert dikembalikan dari callback transaksi, sehingga GORM membatalkan transaksi dengan `ROLLBACK`; hanya jika semua langkah berhasil transaksi di-`COMMIT`. Dengan demikian tidak ada booking tanpa item/pembayaran akibat kegagalan di tengah alur.

Semua tabel transaksi memakai `customer_id` yang sama. Karena tabel-tabel tersebut colocated pada shard pelanggan yang sama, transaksi diarahkan ke shard yang sama di Citus; kendala foreign key tetap memvalidasi customer, booking, dan jenis tiket. Endpoint ini belum memanggil payment provider eksternal—record pembayaran hanya dibuat dengan status `pending`. Jika commit sukses tetapi koneksi terputus sebelum respons diterima klien, hasil commit dapat tidak diketahui oleh klien; untuk penggunaan produksi, tambahkan idempotency key agar retry tidak membuat pemesanan duplikat.

Test endpoint dan repository dapat dijalankan dengan:

```sh
go test ./...
```

Test repository memverifikasi jalur `COMMIT` saat semua insert berhasil serta `ROLLBACK` ketika insert item gagal setelah booking sempat ditulis. Test handler juga memverifikasi respons sukses, error penyimpanan, dan validasi request.

## Menghentikan dan menghapus data

Hentikan container tanpa menghapus database:

```sh
podman compose down
```

Untuk menghapus seluruh data lab dan mengulang inisialisasi dari nol:

```sh
podman compose down -v
```

`down -v` menghapus semua volume database secara permanen. Setelah itu, `podman compose up -d` akan menjalankan ulang script inisialisasi.
