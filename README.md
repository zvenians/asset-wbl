# WBL Asset Intelligence — pengembangan Phase 01

Monorepo demo operasional WBL. **Implementasi Phase 01 belum lengkap dan belum layak produksi.** Seluruh identitas dan data seed adalah simulasi.

## Backup database demo

Script PowerShell 7 memakai `pg_dump`/`pg_restore` dari instalasi PostgreSQL. Tetapkan `DATABASE_URL` melalui environment dan `PG_BIN_DIR` bila executable belum tersedia pada PATH. Kredensial dikirim melalui environment proses, bukan argumen perintah. Backup default disimpan di profil pengguna di luar repository; file yang sudah ada tidak ditimpa.

```powershell
$env:PG_BIN_DIR = 'C:/Program Files/PostgreSQL/17/bin'
./scripts/backup-postgres.ps1
```

Untuk restore, buat database demo **kosong**, arahkan `DATABASE_URL` ke database tersebut, lalu jalankan:

```powershell
$env:WBL_APP_ENV = 'local'
./scripts/restore-demo-postgres.ps1 -BackupPath 'C:/path-di-luar-repo/wbl-backup.dump'
```

Nama tujuan harus diawali `wbl_demo`, `wbl_preview`, `wbl_restore` atau `wbl_test`. Restore menolak environment produksi dan database yang sudah memiliki tabel. Target demo cloud juga membutuhkan `-AllowRemoteDemo` secara eksplisit. Script tidak membuat, menghapus atau menimpa database tujuan. Simpan lampiran lokal atau snapshot private object storage bersama backup database; dump PostgreSQL menyimpan metadata dan relasi file, bukan isi object storage. Uji foto dan dokumen setelah restore.

Pengujian lokal PostgreSQL 17 memulihkan 439 aset, 471 work order, 27 versi dokumen dan dua koreksi keuangan ke database kosong, dengan jumlah yang sama seperti sumber. Target yang sudah berisi tabel serta environment produksi ditolak. Angka ini merupakan data uji, bukan jumlah aset perusahaan.

Tersedia API Go/Chi untuk login, aset, mutasi, peta lokasi berbasis hierarki yang tersedia, import/export Excel dengan review duplikat, laporan kerusakan dan foto privat, work order, dokumen privat, notifikasi, ledger penyusutan simulasi, riwayat perpanjangan kendaraan dan pembaruan jatuh tempo, pembuatan akun dan perubahan peran oleh admin, serta pembacaan audit trail oleh admin. Perubahan peran mengakhiri sesi aktif pengguna terkait. Workspace React memakai desain editorial natural, font IBM Plex Sans dan Source Code Pro, ikon Lucide, logo resmi WBL, foto resmi BSB/PAM Tower, dashboard dari data database, label QR aset, dan command palette. Portal Vue memakai desain yang sama serta pemindaian QR kamera pada browser yang mendukung BarcodeDetector. Worker menangani preventive maintenance dan email SMTP. Migrasi demo mengisi 370 aset, 50 rencana preventive, dan 30 laporan simulasi.

## Demo untuk manajemen

Gunakan database demo yang terpisah dan jalankan aplikasi secara lokal. Workspace tersedia di `http://localhost:8080/` dan portal pelaporan di `http://localhost:8080/pelaporan/`. Keduanya terhubung ke API dan database yang sama.

Untuk menjalankan seluruh demo sekaligus, gunakan `docker compose --profile app up --build -d`. Profil ini menjalankan PostgreSQL, migrasi, workspace, portal pelaporan, worker, dan Mailpit. Data dan lampiran demo disimpan di volume Docker. Jalankan `docker compose --profile app ps` untuk melihat kondisi layanannya.

Setup manual tersedia di bawah.

Prasyarat: Node.js 22, pnpm, Go 1.26+, PostgreSQL 17, dan Goose. Docker Compose menyediakan PostgreSQL dan Mailpit untuk demo lokal.

1. Salin `.env.example` ke `.env` dan sesuaikan. Jangan commit `.env`.
2. Jalankan `docker compose up -d`. Setelah PostgreSQL siap, ekspor variabel dari `.env` lalu jalankan `goose -dir backend/migrations postgres "$DATABASE_URL" up`. PowerShell tidak memuat variabel dari `.env` secara otomatis.
3. Dari root repo, jalankan `pnpm install --frozen-lockfile` dan `pnpm build`.
4. Dari folder `backend`, dengan variabel `.env` tersedia, jalankan perintah Bash berikut.

   ```sh
   API_ADDR=127.0.0.1:8080 WEB_DIST_DIR=../apps/workspace/dist PORTAL_DIST_DIR=../apps/reporting-portal/dist go run ./cmd/server
   ```

   Di PowerShell, tetapkan `$env:API_ADDR = '127.0.0.1:8080'`, `$env:WEB_DIST_DIR = '../apps/workspace/dist'`, dan `$env:PORTAL_DIST_DIR = '../apps/reporting-portal/dist'` sebelum menjalankan `go run ./cmd/server`.

5. Jalankan `go run ./cmd/worker` dari folder `backend` pada terminal terpisah dengan variabel lingkungan yang sama. Buka Mailpit di `http://localhost:8025`. Email demo dibatasi oleh `DEMO_EMAIL_ALLOWLIST`.

Alur demo yang disarankan

1. Masuk sebagai admin dan buka dashboard. Buat aset demo, cari dengan nomor inventaris, lalu pindahkan ke lokasi tujuan.
2. Buka portal pelaporan di tab lain. Masuk sebagai pelapor, cari aset tadi, lalu kirim laporan dengan foto.
3. Kembali ke workspace. Tinjau foto, terima laporan, lalu jalankan work order sampai selesai. Muat ulang portal untuk melihat status terbaru.
4. Tunjukkan perpanjangan kendaraan, arsip dokumen, atau ledger penyusutan simulasi sesuai fokus pembahasan.

Saat mengembangkan antarmuka, gunakan `pnpm dev:workspace` dan `pnpm dev:portal` dengan API pada port 8080. Uji kompilasi backend dengan `go test ./...` dari folder `backend`.

Migrasi kedua membuat akun demo lokal untuk peran admin, staff, dan pelapor. Gunakan akun tersebut hanya pada database demo terpisah; sebelum menggunakan lingkungan bersama, ganti seluruh kata sandi demo dan jangan aktifkan seed pada data perusahaan.

Ledger penyusutan dan period locking tersedia sebagai **simulasi**, bukan kebijakan Accounting WBL. Koreksi dan perpanjangan legalitas serta ekspor PDF operasional sudah tersedia; cakupan lengkap enterprise masih dicatat di `verification/checklist.md`. Spesifikasi OpenAPI 3.0.3 disajikan oleh API di `/api/v1/openapi.json`, mencakup autentikasi, kontrak request/response dan akses file privat. Tes membandingkan spesifikasi dengan route Go yang terdaftar. Pemindaian kamera belum diuji pada perangkat fisik. Logo dan foto resmi tercatat beserta sumbernya di `ASSETS.md`; hak publikasi perlu dipastikan sebelum rilis publik. Konfigurasi Vercel membangun workspace dan portal pelaporan di `/pelaporan/`. Aplikasi web memakai API Go di origin yang sama secara default. Untuk deployment Vercel dengan backend terpisah, tetapkan `VITE_WBL_API_ORIGIN` ke URL HTTPS API, lalu masukkan origin frontend yang diizinkan ke `WEB_ORIGIN` pada backend (pisahkan dengan koma jika lebih dari satu). Untuk demo yang memakai data dan alur transaksi, jalankan kedua frontend melalui API Go seperti langkah di atas. Deployment online lengkap memerlukan API, worker, PostgreSQL, dan penyimpanan privat yang persisten.


## Penyusutan dan revaluasi WBL

Menu **Penyusutan** menampilkan register komersial internal dengan filter periode, unit bisnis, dan kategori. Tabel memperlihatkan biaya perolehan, dasar hitung aktif, beban untuk bulan terpilih, akumulasi dasar aktif, selisih revaluasi, dan nilai buku akhir. Selama tab terlihat, angka diperbarui setiap 15 detik. Aset tanpa profil lengkap ditandai agar dapat ditinjau sebelum rekonsiliasi. Register komersial dihitung ulang dari transaksi dan profil aset. Riwayat ledger simulasi terdahulu tetap dapat dibuka dari menu ini.

Untuk aset baru, tanggal perolehan 1–15 memulai beban pada bulan perolehan. Tanggal 16 hingga akhir bulan memulai beban pada bulan berikutnya. Formulir menampilkan estimasi beban bulan pertama berdasarkan harga perolehan, nilai residu, dan umur manfaat. Nilai awal umur manfaat adalah 48 bulan untuk Peralatan, 96 untuk Mesin dan Kendaraan, 240 untuk Bangunan dan Bangunan PI, serta tanpa penyusutan untuk Tanah dan Tanah PI. Umur aset yang disusutkan dapat ditentukan per aset.

Menu **Revaluasi** digunakan sewaktu-waktu saat ada hasil penilaian. Setiap usulan diterapkan secara manual oleh administrator. Revaluasi mencatat tanggal penilaian, nomor laporan KJPP, nilai wajar, residu, dan sisa umur manfaat per aset. Usulan memperlihatkan nilai buku dan selisih sebelum diterapkan. Saat administrator menerapkannya, sistem menyimpan nilai buku sebelumnya dan identitas administrator, lalu memakai dasar baru secara prospektif mulai bulan berikutnya. Selisih tersaji terpisah dari beban penyusutan. Sistem menolak tanggal yang memengaruhi periode ledger yang sudah dikunci atau mendahului revaluasi yang telah diterapkan.

Registrasi aset menggunakan bangunan dan lantai/area dari master lokasi unit bisnis. Administrator dapat menambah bangunan dan lantai/area dari menu Lokasi & Mapping. Lokasi spesifik, nomor seri, PIC, kondisi, dan foto privat dapat dicatat saat registrasi. Lampiran JPEG/PNG maksimal 8 MB. Data produksi memerlukan master unit dan lokasi yang sudah direkonsiliasi.

Integrasi ini belum memindahkan saldo historis dari workbook perusahaan. Untuk pemindahan, cocokkan nilai buku dan akumulasi per tanggal cutover dengan Accounting serta tinjau duplikat nomor, baris penyesuaian, perpindahan kategori, dan saldo awal. Perlakuan fiskal, jurnal akuntansi revaluasi, dan kebijakan penguncian register baru memerlukan konfigurasi tersendiri.

### Skenario demo penyusutan dan revaluasi

- Di **Penyusutan**, pilih bulan sebelum tanggal instalasi, unit **Estate**, dan kategori **Peralatan**. Bandingkan `SIM-WBL-014`, `SIM-WBL-015`, dan `SIM-WBL-016`. Ketiganya memakai biaya dan umur manfaat yang sama. Pindahkan filter ke bulan berikutnya untuk melihat kapan beban aset tanggal 16 mulai tercatat.
- Di **Revaluasi**, dua draf KJPP fiktif memperlihatkan skenario nilai naik untuk Bangunan PI dan nilai turun untuk Tanah PI. Periksa nilai buku dan selisih, terapkan salah satu draf, lalu buka **Penyusutan** pada bulan berlaku untuk melihat dampaknya. Sebelum diterapkan, draf belum mengubah angka.

Semua entri demo dibuat dari data sintetis. Workbook perusahaan hanya menjadi referensi untuk alur dan perhitungan.

## Disposal (cabang pengembangan)

Jalankan migrasi `backend/migrations/00009_disposal_requests.sql`, `00010_disposal_accounting.sql`, dan `00011_disposal_details.sql` sebelum membuka workspace terbaru. Menu **Disposal** memerlukan login staff atau admin. Dari detail aset, pilih **Unggah dokumen** untuk membuat dokumen privat yang langsung ditautkan ke aset. Alasan rusak memerlukan laporan pada aset yang sama beserta foto kerusakan; alasan hilang memerlukan laporan kehilangan dan tidak mewajibkan foto. Setelah itu pilih **Ajukan disposal** dan lampirkan dokumen serta laporan bila diperlukan.

Alur tersedia: pengajuan → permintaan revisi/penolakan/persetujuan oleh admin → realisasi oleh admin. Pemohon dapat membatalkan pengajuan yang belum disetujui. Admin yang membuat pengajuan tidak dapat menyetujui atau merealisasikan pengajuannya sendiri. Nomor pengajuan, metode pelepasan, estimasi dan hasil aktual dicatat; setiap perubahan status masuk ke `disposal_events` dan `audit_log`. Persetujuan tidak mengarsipkan aset; realisasi mengarsipkan aset dan menonaktifkan jadwal preventive. Realisasi menolak periode penyusutan yang sudah terkunci. Endpoint pengarsipan langsung sekarang memberi respons 409 agar tidak melewati pemeriksaan. Daftar pengajuan memiliki pencarian, filter status, dan pagination.

**Batas saat ini:** pengajuan yang dikembalikan dapat diperbaiki dan dikirim ulang oleh pemohon. Tanggal efektif dan pencatatan historis penyusutan sesudah realisasi harus direkonsiliasi dengan Accounting; register historis mengikuti tanggal efektif disposal dengan batas akhir bulan seperti aturan arsip sebelumnya. Kebijakan cutoff ini harus disetujui Accounting; sistem belum menghitung jurnal atau rugi/laba pelepasan. Migrasi ini menambah tabel tanpa memindahkan atau menghapus data lama. Kanvas netral dan aksi utama berwarna slate dipakai bersama; teks dan angka finansial memakai IBM Plex Sans, sedangkan pengenal teknis memakai Source Code Pro. Komponen Coss UI dipakai pada login dan disposal, Animate UI pada dialog pencarian, dan Inspira UI pada pembuka portal. Adopsi komponen ke seluruh halaman dan verifikasi visual di browser masih diperlukan sebelum menyebut transformasi desain selesai.


### Dokumen kendaraan dan pengingat simulasi

Administrator dapat membuka aset di **Kendaraan** untuk menambahkan STNK atau BPKB dan melihat versi sebelumnya. Lampiran memakai penyimpanan privat. Pada demo, worker membuat pengingat jatuh tempo dokumen dan perpanjangan kendaraan dalam 30 hari kalender WITA. Untuk scheduler eksternal, jalankan `go run ./cmd/worker -once` dari folder `backend` dengan database dan konfigurasi SMTP lingkungan terkait. Mode biasa memproses antrean setiap menit. Pengiriman email tetap mengikuti allowlist demo.

### Lingkungan dan kebijakan disposal

Realisasi simulasi memerlukan `WBL_DISPOSAL_POLICY=demo-opening-v1`. Gunakan `WBL_APP_ENV=local` pada database pengembangan atau `preview` pada preview terisolasi. Alias produksi Vercel untuk demo manajemen memerlukan `WBL_APP_ENV=management-demo`, database dummy tersendiri, store Blob privat tersendiri, dan worker terpisah. Provisioning database demo harus mengisi satu baris `wbl_demo_environment_binding` dengan UUID lingkungan dan hostname store privat. Keduanya harus cocok dengan `WBL_DEMO_ENV_ID` dan `WBL_PRIVATE_STORE_HOST`. Migrasi meninggalkan tabel binding kosong. Gunakan `company-production` untuk perusahaan. Kebijakan simulasi ditolak di sana sampai diputuskan kebijakan Accounting yang resmi.

### Menyiapkan katalog demo WBL

Jalankan hanya pada database lokal atau preview **terisolasi** berisi data sintetis.
Setelah semua migrasi selesai, jalankan:

```sh
psql "$DATABASE_URL" -X -v ON_ERROR_STOP=1 -f scripts/refresh-demo-catalog.sql
```

Katalog demo memakai nama jenis aset dan model yang mencerminkan inventaris WBL.
Nomor inventaris, harga perolehan, nilai buku, dokumen, dan catatan historis tidak
diimpor dari data perusahaan. Lima unit aktif demo adalah Developer, Estate,
Pentacity, Ewalk, dan CNC. Unit demo lama ditandai arsip; referensi historis tetap
tersedia. Penempatan contoh bukan pemetaan organisasi resmi.
