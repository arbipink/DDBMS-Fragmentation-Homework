# Cluster Citus — pemesanan tiket

Panduan singkat menjalankan, memeriksa, dan mematikan lingkungan lab Citus/PostgreSQL (1 coordinator dan 3 worker). Untuk keputusan desain database, lihat [sharding.md](sharding.md); untuk menjalankan dan memakai API, lihat [API.md](API.md).

## Prasyarat

- Podman
- `podman compose` dengan provider Compose yang terpasang dan terkonfigurasi

## Menjalankan cluster

Jalankan dari direktori proyek:

```sh
cp .env.example .env
```

Periksa konfigurasi di `.env`, terutama `DB_PORT`. Port coordinator default dapat diubah bila `5432` sudah digunakan.

```sh
podman compose up -d
podman compose ps
```
Tunggu sampai semua service berstatus `Up`/`healthy` sebelum menggunakan database.

Jalankan untuk membuat database dan seed data:

```sh
podman exec -i ddbms-fragmentation-homework-coordinator-1 psql -U postgres -d ticketing < ./init/01-ticketing.sql
podman exec -i ddbms-fragmentation-homework-coordinator-1 psql -U postgres -d ticketing < ./init/02-seed.sql
```

Untuk memeriksa worker yang aktif:

```sh
podman compose exec coordinator psql -U postgres -d ticketing -c "SELECT * FROM citus_get_active_worker_nodes();"
```

Hasil normal menampilkan `worker1`, `worker2`, dan `worker3`. Untuk melihat tabel Citus yang terdaftar:

```sh
podman compose exec coordinator psql -U postgres -d ticketing -c "SELECT * FROM citus_tables;"
```

Buka prompt SQL interaktif melalui coordinator:

```sh
podman compose exec coordinator psql -U postgres -d ticketing
```

Aplikasi yang berjalan di host mengakses coordinator lewat `localhost:<DB_PORT>`. Konfigurasi koneksi aplikasi dan cara menjalankan API dijelaskan di [API.md](API.md).

## Mematikan cluster

Hentikan container tanpa menghapus data database:

```sh
podman compose down
```

Untuk menginisialisasi ulang dari kondisi kosong, hapus seluruh volume lalu jalankan kembali cluster:

```sh
podman compose down -v
podman compose up -d
```

> **Peringatan:** `podman compose down -v` menghapus permanen seluruh data coordinator dan worker. Seed demo akan dimuat ulang saat cluster dimulai kembali.

## Kalau gak mau ribet
pertama jika belum menjalankan `chmod +x ./start.sh`, jalankan
```sh
chmod +x ./start.sh
```
lalu jalankan
```sh
./start.sh
```
untuk menghentikan dan membersihkan cluster cukup tekan `Ctrl+C`.
