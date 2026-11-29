# WBL Asset Management Phase 01

Monorepo demo operasional WBL. **Implementasi Phase 01 belum lengkap dan belum layak produksi.** Seluruh identitas dan data seed adalah simulasi.

Tersedia API Go/Chi untuk login, aset, mutasi, peta lokasi berbasis hierarki yang tersedia, import/export Excel dengan review duplikat, laporan kerusakan dan foto privat, work order, dokumen privat, notifikasi, ledger penyusutan simulasi, riwayat perpanjangan kendaraan dan pembaruan jatuh tempo, pembuatan akun dan perubahan peran oleh admin, serta pembacaan audit trail oleh admin. Perubahan peran mengakhiri sesi aktif pengguna terkait. Workspace React memakai desain editorial netral/indigo, font Geist, ikon Lucide, logo resmi WBL, foto resmi BSB/PAM Tower, dashboard dari data database, label QR aset, dan command palette. Portal Vue memakai desain yang sama serta pemindaian QR kamera pada browser yang mendukung BarcodeDetector. Worker menangani preventive maintenance dan email SMTP. Migrasi demo mengisi 365 aset, 50 rencana preventive, dan 30 laporan simulasi.

## Demo untuk manajemen

Gunakan database demo yang terpisah dan jalankan aplikasi secara lokal. Workspace tersedia di `http://localhost:8080/` dan portal pelaporan di `http://localhost:8080/pelaporan/`. Keduanya terhubung ke API dan database yang sama.

Prasyarat: Node.js 22, pnpm, Go 1.26+, PostgreSQL 17, dan Goose. Docker Compose menyediakan PostgreSQL dan Mailpit untuk demo lokal.

1. Salin `.env.example` ke `.env` dan sesuaikan. Jangan commit `.env`.
2. Jalankan `docker compose up -d`. Setelah PostgreSQL siap, ekspor variabel dari `.env` lalu jalankan `goose -dir backend/migrations postgres "$DATABASE_URL" up`. PowerShell tidak memuat variabel dari `.env` secara otomatis.
3. Dari root repo, jalankan `pnpm install --frozen-lockfile` dan `pnpm build`.
4. Dari folder `backend`, dengan variabel `.env` tersedia, jalankan perintah Bash berikut.

   ```sh
   API_ADDR=127.0.0.1:8080 WEB_DIST_DIR=../apps/workspace/dist PORTAL_DIST_DIR=../apps/reporting-portal/dist go run ./cmd/api
   ```

   Di PowerShell, tetapkan `$env:API_ADDR = '127.0.0.1:8080'`, `$env:WEB_DIST_DIR = '../apps/workspace/dist'`, dan `$env:PORTAL_DIST_DIR = '../apps/reporting-portal/dist'` sebelum menjalankan `go run ./cmd/api`.

5. Jalankan `go run ./cmd/worker` dari folder `backend` pada terminal terpisah dengan variabel lingkungan yang sama. Buka Mailpit di `http://localhost:8025`. Email demo dibatasi oleh `DEMO_EMAIL_ALLOWLIST`.

Alur demo yang disarankan

1. Masuk sebagai admin dan buka dashboard. Buat aset demo, cari dengan nomor inventaris, lalu pindahkan ke lokasi tujuan.
2. Buka portal pelaporan di tab lain. Masuk sebagai pelapor, cari aset tadi, lalu kirim laporan dengan foto.
3. Kembali ke workspace. Tinjau foto, terima laporan, lalu jalankan work order sampai selesai. Muat ulang portal untuk melihat status terbaru.
4. Tunjukkan perpanjangan kendaraan, arsip dokumen, atau ledger penyusutan simulasi sesuai fokus pembahasan.

Saat mengembangkan antarmuka, gunakan `pnpm dev:workspace` dan `pnpm dev:portal` dengan API pada port 8080. Uji kompilasi backend dengan `go test ./...` dari folder `backend`.

Migrasi kedua membuat akun demo lokal: `admin@demo.wbl.test` / `DemoAdmin!2026`, `staff@demo.wbl.test` / `DemoStaff!2026`, dan `reporter@demo.wbl.test` / `DemoReport!2026`. Kredensial ini hanya untuk lingkungan development.

Ledger penyusutan dan period locking tersedia sebagai **simulasi**, bukan kebijakan Accounting WBL. Belum tersedia workflow legalitas properti, unggah STNK/BPKB yang terkait langsung ke kendaraan, penonaktifan akun dan reset kata sandi melalui UI, laporan PDF, OpenAPI, serta seluruh detail ERD/PRD. Pemindaian kamera belum diuji pada perangkat fisik. Logo dan foto resmi tercatat beserta sumbernya di `ASSETS.md`; hak publikasi perlu dipastikan sebelum rilis publik. Konfigurasi Vercel di repo membangun frontend workspace. Untuk demo yang memakai data dan alur transaksi, jalankan kedua frontend melalui API Go seperti langkah di atas. Deployment online lengkap memerlukan API, worker, PostgreSQL, dan penyimpanan privat yang persisten.
