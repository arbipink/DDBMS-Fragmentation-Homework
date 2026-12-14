# Benchmark

## List Command

```bash
npx autocannon -c 15 -d 20 http://localhost:8080/customers/<CUSTOMER_UUID>/bookings
npx autocannon -c 15 -d 20 http://localhost:8080/bookings/summary
npx autocannon -c 15 -d 20 http://localhost:8080/events
npx autocannon -c 15 -d 20 'http://localhost:8080/ticket-types?event_id=<EVENT_UUID>'
```

## Perbandingan Hasil (1, 2, dan 3 Shard)

Parameter pengujian: 15 koneksi, durasi 20 detik. Shard 1 dipakai sebagai acuan (baseline).

### Requests/sec (rata-rata, lebih tinggi lebih baik)

| Endpoint | Shard 1 | Shard 2 | Shard 3 |
|---|---:|---:|---:|
| `/customers/:uuid/bookings` | 11,834.1 | 12,035.5 | 11,911.5 |
| `/bookings/summary` | 12,405.3 | 9,258.75 | 7,567.4 |
| `/events` | 12,688.1 | 12,853.9 | 12,824.1 |
| `/ticket-types?event_id=` | 11,778.3 | 11,919.7 | 11,652.3 |

### Latensi Rata-rata (lebih rendah lebih baik)

| Endpoint | Shard 1 | Shard 2 | Shard 3 |
|---|---:|---:|---:|
| `/customers/:uuid/bookings` | 0.73 ms | 0.70 ms | 0.71 ms |
| `/bookings/summary` | 0.64 ms | 1.16 ms | 1.49 ms |
| `/events` | 0.60 ms | 0.58 ms | 0.59 ms |
| `/ticket-types?event_id=` | 0.72 ms | 0.71 ms | 0.74 ms |

### Latensi p99 (lebih rendah lebih baik)

| Endpoint | Shard 1 | Shard 2 | Shard 3 |
|---|---:|---:|---:|
| `/customers/:uuid/bookings` | 4 ms | 3 ms | 4 ms |
| `/bookings/summary` | 3 ms | 4 ms | 5 ms |
| `/events` | 4 ms | 3 ms | 3 ms |
| `/ticket-types?event_id=` | 4 ms | 4 ms | 4 ms |

### MB Read (total selama 20 detik)

| Endpoint | Shard 1 | Shard 2 | Shard 3 |
|---|---:|---:|---:|
| `/customers/:uuid/bookings` | 108 MB | 110 MB | 109 MB |
| `/bookings/summary` | 43.7 MB | 32.6 MB | 26.6 MB |
| `/events` | 133 MB | 135 MB | 135 MB |
| `/ticket-types?event_id=` | 102 MB | 103 MB | 100 MB |

### Kesimpulan

- `/bookings/summary` makin lambat saat shard bertambah: dibanding 1 shard, throughput turun sekitar 25% pada 2 shard dan 39% pada 3 shard. Latensi rata-ratanya naik dari 0.64 ms menjadi 1.16 ms dan 1.49 ms.
- Tiga endpoint lainnya hampir setara di semua konfigurasi (selisih throughput di bawah 2% terhadap 1 shard).
- MB read mengikuti jumlah request yang terlayani, sehingga nilai yang lebih kecil bukan berarti lebih efisien.
- Setiap skenario hanya diuji satu kali, jadi selisih kecil bisa jadi hanya variasi pengukuran.

## Screenshot Hasil Pengujian

### Customer Bookings

**Shard 1**

![Shard 1 - Customer Bookings](images/Shard1_CustomerBookings.png)

**Shard 2**

![Shard 2 - Customer Bookings](images/Shard2_Customer_Bookings.png)

**Shard 3**

![Shard 3 - Customer Bookings](images/Shard3_Customer_Bookings.png)

### Bookings Summary

**Shard 1**

![Shard 1 - Bookings Summary](images/Shard1_BookingsSummary.png)

**Shard 2**

![Shard 2 - Bookings Summary](images/Shard2_BookingsSummary.png)

**Shard 3**

![Shard 3 - Bookings Summary](images/Shard3_BookingsSummary.png)

### Events

**Shard 1**

![Shard 1 - Events](images/Shard1_Events.png)

**Shard 2**

![Shard 2 - Events](images/Shard2_Events.png)

**Shard 3**

![Shard 3 - Events](images/Shard3_Events.png)

### Ticket Types

**Shard 1**

![Shard 1 - Ticket Types](images/Shard1_TicketTypes.png)

**Shard 2**

![Shard 2 - Ticket Types](images/Shard2_TicketTypes.png)

**Shard 3**

![Shard 3 - Ticket Types](images/Shard3_TicketTypes.png)
