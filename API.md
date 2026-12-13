# API Go

API menggunakan Go 1.22+, `net/http`, GORM, dan pola model–repository–service–handler. Semua query dikirim ke coordinator; Citus meneruskannya ke shard atau worker yang sesuai. Jalankan cluster database terlebih dahulu mengikuti [readme.MD](readme.MD).

## Menjalankan API

Pastikan `.env` berisi konfigurasi API dan database: `APP_PORT`, `DB_HOST`, `DB_PORT`, `DB_SSLMODE`, `POSTGRES_DB`, `POSTGRES_USER`, dan `POSTGRES_PASSWORD`. Untuk koneksi dari host ke Compose, `DB_HOST` biasanya `localhost` dan `DB_PORT` harus sesuai port coordinator yang dipublikasikan.

```sh
go mod tidy
go run .
```

API memuat `.env` saat startup; variabel yang sudah disetel di shell tetap diprioritaskan. API mendengarkan pada `APP_PORT` (contoh di bawah menggunakan `8080`).

## Endpoint

| Method | Endpoint | Keterangan |
| --- | --- | --- |
| `POST` | `/bookings` | Membuat booking, item tiket, dan pembayaran pending dalam satu transaksi. |
| `POST` | `/bookings/transfer` | Memindahkan booking antarpelanggan dengan pola Saga dan kompensasi. |
| `GET` | `/customers/{customer_id}/bookings` | Daftar booking untuk pelanggan. Filter `customer_id` merupakan kunci shard. |
| `GET` | `/bookings/summary` | Ringkasan booking global; Citus melakukan scatter-gather lintas shard. |
| `GET` | `/events` | Daftar acara dari reference table. |
| `GET` | `/ticket-types` | Daftar jenis tiket; dapat difilter dengan `?event_id={event_id}`. |

Contoh pemanggilan:

```sh
curl -X POST http://localhost:8080/bookings \
  -H 'Content-Type: application/json' \
  -d '{"customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","items":[{"ticket_type_id":"e12194b1-292c-4d6b-86a0-4001d3fc27db","quantity":2}]}'
curl -X POST http://localhost:8080/bookings/transfer \
  -H 'Content-Type: application/json' \
  -d '{"source_customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","target_customer_id":"12345678-8a19-2de1-70b3-414e3fdb4265","booking_id":"6b9986a3-938b-4bfb-84e2-234a0c428561"}'
curl http://localhost:8080/customers/387dc94c-8a19-2de1-70b3-414e3fdb4265/bookings
curl http://localhost:8080/bookings/summary
curl http://localhost:8080/events
curl 'http://localhost:8080/ticket-types?event_id=e12194b1-292c-4d6b-86a0-4001d3fc27db'
```

### Membuat booking

`POST /bookings` menerima JSON dengan `customer_id` UUID dan `items` berisi 1–50 objek. Setiap objek berisi `ticket_type_id` UUID serta `quantity` positif; satu jenis tiket tidak boleh muncul lebih dari sekali.

```json
{
  "customer_id": "387dc94c-8a19-2de1-70b3-414e3fdb4265",
  "items": [
    {
      "ticket_type_id": "e12194b1-292c-4d6b-86a0-4001d3fc27db",
      "quantity": 2
    }
  ]
}
```

Harga dihitung dari katalog `ticket_types` di database, bukan dari input klien. Jika berhasil, endpoint mengembalikan `201 Created` dan objek booking berstatus `pending`. Kesalahan validasi/request mengembalikan HTTP `400`; kegagalan penyimpanan mengembalikan HTTP `500` dengan pesan umum. Respons sukses lainnya berupa JSON; ringkasan memiliki bentuk seperti `{"total":200,"paid":100,"pending":100,"cancelled":0}`.

### Keamanan transaksi dan kegagalan

Repository menjalankan alur dalam satu transaksi GORM (`db.Transaction`): membaca harga tiket, menulis `bookings`, menulis semua `booking_items`, lalu menulis satu `payments` berstatus `pending`. Semua tabel transaksi membawa `customer_id` yang sama dan colocated pada shard pelanggan, sehingga penulisan satu booking berada pada shard yang sama.

Jika pembacaan atau salah satu insert gagal, error dikembalikan dari callback transaksi dan GORM menjalankan `ROLLBACK`. Booking yang mungkin sudah sempat ditulis tidak tertinggal tanpa item atau pembayaran. `COMMIT` hanya dilakukan setelah seluruh langkah berhasil. ID booking dan pembayaran dibuat sebelum penulisan. Endpoint ini belum memanggil payment provider eksternal; record pembayaran hanya mencatat status `pending`.

Jika commit berhasil tetapi koneksi terputus sebelum respons diterima, klien mungkin tidak tahu apakah transaksi sudah tersimpan. Untuk penggunaan produksi, tambahkan idempotency key agar retry tidak membuat booking duplikat.

### Transfer booking lintas shard dengan Saga

`POST /bookings/transfer` menerima `source_customer_id`, `target_customer_id`, dan `booking_id` dalam JSON. Kedua customer harus berbeda dan benar-benar dipetakan Citus ke shard berbeda (diperiksa dengan `get_shard_id_for_distribution_column`); booking sumber harus ada dan belum berstatus `cancelled`. Endpoint mempertahankan `booking_id`, item, status booking, serta riwayat pembayaran/provider reference ketika memindahkan kepemilikan ke customer tujuan. Endpoint tidak memanggil payment provider dan tidak melakukan charge/refund.

Contoh body:

```json
{
  "source_customer_id": "387dc94c-8a19-2de1-70b3-414e3fdb4265",
  "target_customer_id": "12345678-8a19-2de1-70b3-414e3fdb4265",
  "booking_id": "6b9986a3-938b-4bfb-84e2-234a0c428561"
}
```

Saga memakai transaksi lokal terpisah untuk shard sumber dan tujuan; tidak ada transaksi database yang menahan lock lintas shard:

1. Pastikan source dan target benar-benar berada di shard berbeda, lalu baca snapshot booking, item, dan pembayaran dari customer sumber.
2. Buat booking tujuan berstatus sementara `cancelled` beserta itemnya dalam satu transaksi lokal. Bila gagal, transaksi ini rollback dan sumber belum berubah.
3. Ubah booking sumber menjadi `cancelled` dalam transaksi lokal tersendiri. Update bersyarat pada status awal agar perubahan bersamaan tidak ditimpa.
4. Salin pembayaran ke tujuan lalu pulihkan status booking asal dalam transaksi lokal tujuan.

Jika langkah 3 gagal, API menghapus salinan tujuan lalu mencoba memulihkan status sumber (termasuk jika hasil commit sumber tidak pasti). Jika langkah 4 gagal, API lebih dulu menghapus booking/item/pembayaran tujuan, baru memulihkan status sumber. Urutan ini mencegah dua salinan aktif bila penghapusan tujuan gagal. Bila seluruh kompensasi berhasil, kondisi bisnis kembali ke sumber seperti semula; request tetap mengembalikan HTTP `500` karena transfer tidak selesai. Bila kompensasi gagal, API mengembalikan HTTP `500` dengan pesan bahwa rekonsiliasi manual diperlukan. Dalam keadaan itu, periksa kedua customer menggunakan `booking_id` sebelum retry.

Jika berhasil seluruhnya, sumber tetap tersimpan sebagai `cancelled` untuk audit dan tujuan memiliki booking aktif dengan status semula. Respons `200 OK` berisi `source_customer_id`, `target_customer_id`, `booking_id`, dan `status`. Request tidak valid mengembalikan `400`, booking sumber tidak ditemukan `404`, dan booking yang sudah dibatalkan/berubah atau source-target berada pada shard yang sama `409`.

Karena tidak ada saga ledger/outbox persisten di skema saat ini, kompensasi yang gagal membutuhkan rekonsiliasi operator; proses tidak otomatis dilanjutkan setelah API berhenti. Ada juga jendela singkat saat salinan tujuan masih `cancelled` sebelum langkah finalisasi. Ini adalah Saga sinkron untuk demonstrasi, bukan workflow durable untuk produksi.

## Test

Jalankan semua test dari direktori proyek:

```sh
go test ./...
```

Test handler memeriksa respons sukses, kegagalan service, dan validasi request. Test repository memakai `sqlmock` untuk memastikan seluruh insert diakhiri `COMMIT`, dan kegagalan insert item setelah booking ditulis diakhiri `ROLLBACK`, tanpa memerlukan database Citus yang sedang berjalan.
