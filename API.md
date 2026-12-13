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

### Keamanan transaksi & kegagalan booking

Semua operasi berada dalam **satu transaksi GORM** pada shard `customer_id` yang sama. Harga diambil dari katalog database; API tidak memercayai harga dari klien dan belum memanggil payment provider.

```mermaid
flowchart TD
    A[Validasi request] --> B[Mulai transaksi lokal]
    B --> C[Baca harga ticket_types]
    C --> D[Tulis booking]
    D --> E[Tulis semua booking_items]
    E --> F[Tulis payment: pending]
    F --> G{COMMIT berhasil?}
    G -- Ya --> H[201 Created]
    G -- Tidak --> R[ROLLBACK]
    C -. Gagal .-> R
    D -. Gagal .-> R
    E -. Gagal .-> R
    F -. Gagal .-> R
    R --> X[500 · tidak ada booking parsial]
    H -. Respons terputus .-> U[Hasil tidak pasti bagi klien]
```

**Jaminan:** insert apa pun yang gagal membatalkan seluruh transaksi; booking tidak tertinggal tanpa item atau pembayaran. ID dibuat sebelum penulisan. Jika commit sukses tetapi respons hilang, retry dapat menggandakan booking—gunakan **idempotency key** untuk produksi.

### Transfer booking lintas shard · Saga

`POST /bookings/transfer` membutuhkan customer berbeda pada shard Citus berbeda dan booking sumber yang ada serta belum `cancelled`. `booking_id`, item, status, dan riwayat pembayaran/provider reference dipertahankan. Transfer tidak melakukan charge/refund.

```json
{
  "source_customer_id": "387dc94c-8a19-2de1-70b3-414e3fdb4265",
  "target_customer_id": "12345678-8a19-2de1-70b3-414e3fdb4265",
  "booking_id": "6b9986a3-938b-4bfb-84e2-234a0c428561"
}
```

Setiap shard memakai transaksi lokal sendiri—**tidak ada transaksi/lock lintas shard**.

```mermaid
flowchart TD
    A[Validasi shard & booking sumber] --> B[Baca snapshot sumber]
    B --> C[Shard tujuan: salin booking sebagai cancelled + items]
    C -->|Gagal · rollback lokal| N[500 · sumber tetap aktif]
    C --> D[Shard sumber: ubah status menjadi cancelled]
    D -->|Gagal / hasil commit tak pasti| K[Hapus salinan tujuan]
    D -->|Berhasil| E[Shard tujuan: salin payments + aktifkan booking]
    E -->|Gagal| K
    E -->|Berhasil| S[200 · tujuan aktif, sumber cancelled untuk audit]
    K -->|Berhasil| L[Pulihkan status sumber]
    L -->|Berhasil| M[500 · kondisi bisnis dipulihkan]
    L -->|Gagal| R[500 · rekonsiliasi manual wajib]
    K -->|Gagal| R
```

**Kompensasi:** hapus booking/item/payment tujuan **lebih dulu**, lalu pulihkan sumber. Ini mencegah dua salinan aktif bila penghapusan gagal. Jika kompensasi gagal, periksa kedua shard dengan `booking_id` sebelum retry. Saga tidak punya ledger/outbox persisten; proses tidak otomatis dilanjutkan setelah API berhenti, dan salinan tujuan sementara berstatus `cancelled` selama transfer.

| Kondisi | Hasil |
| --- | --- |
| Transfer selesai | `200 OK` · sumber `cancelled`, tujuan aktif |
| Request tidak valid / booking sumber tak ditemukan | `400` / `404` |
| Shard sama atau booking berubah/dibatalkan | `409` |
| Langkah transfer gagal | `500` · kompensasi; mungkin perlu rekonsiliasi manual |

## Test

Jalankan semua test dari direktori proyek:

```sh
go test ./...
```

Test handler memeriksa respons sukses, kegagalan service, dan validasi request. Test repository memakai `sqlmock` untuk memastikan seluruh insert diakhiri `COMMIT`, dan kegagalan insert item setelah booking ditulis diakhiri `ROLLBACK`, tanpa memerlukan database Citus yang sedang berjalan.
