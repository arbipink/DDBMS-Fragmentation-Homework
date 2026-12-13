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
| `GET` | `/customers/{customer_id}/bookings` | Daftar booking untuk pelanggan. Filter `customer_id` merupakan kunci shard. |
| `GET` | `/bookings/summary` | Ringkasan booking global; Citus melakukan scatter-gather lintas shard. |
| `GET` | `/events` | Daftar acara dari reference table. |
| `GET` | `/ticket-types` | Daftar jenis tiket; dapat difilter dengan `?event_id={event_id}`. |

Contoh pemanggilan:

```sh
curl -X POST http://localhost:8080/bookings \
  -H 'Content-Type: application/json' \
  -d '{"customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","items":[{"ticket_type_id":"e12194b1-292c-4d6b-86a0-4001d3fc27db","quantity":2}]}'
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

## Test

Jalankan semua test dari direktori proyek:

```sh
go test ./...
```

Test handler memeriksa respons sukses, kegagalan service, dan validasi request. Test repository memakai `sqlmock` untuk memastikan seluruh insert diakhiri `COMMIT`, dan kegagalan insert item setelah booking ditulis diakhiri `ROLLBACK`, tanpa memerlukan database Citus yang sedang berjalan.
