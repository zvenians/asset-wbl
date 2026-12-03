# Enterprise upgrade evidence

## Perubahan enterprise pada PR #4

Baseline: `224bec4`. Cabang kerja: `codex/enterprise-completion`. Status produk tetap belum selesai; catatan checkpoint lama di bawah dipertahankan sebagai bukti historis.

### Checkpoint 4 Desember: organisasi, lokasi dan legalitas

Lingkungan preview: database `wbl_preview_enterprise` dibuat terpisah pada layanan Neon Free yang telah dimiliki; hanya migrasi dan seed sintetis dijalankan di sana. Berkas baru menggunakan prefix `wbl-preview-enterprise` pada store privat WBL yang sudah ada. Kredensial disimpan sebagai secret Vercel khusus branch `codex/enterprise-completion`; konfigurasi produksi tidak diubah. Node bridge menolak unggahan/penghapusan lintas namespace. API Go meneruskan identitas OIDC runtime hanya ke bridge HTTPS deployment sendiri, mengikuti [dokumentasi Trusted Sources](https://vercel.com/docs/deployment-protection/methods-to-bypass-deployment-protection/trusted-sources). Keberhasilan migrasi dan konfigurasi ini belum berarti preview lolos uji setelah login.

Run reminder `47223678255` menemukan overflow filter legalitas pada tablet dengan nama unit panjang. Perbaikan diterapkan pada kontrol select komponen tabel bersama. Pengujian operasi Chromium lokal setelah perbaikan lulus, termasuk laporan biaya yang kini mencari judul pekerjaan unik agar dapat dijalankan ulang pada database uji yang sama.

Commit `1e26024`, run [47222721420](https://github.com/zvenians/asset-wbl/actions/runs/47222721420), telah lulus seluruh job termasuk tiga browser dan semua tes PostgreSQL. Screenshot hasil diunduh dan tampilan scope, metadata lokasi serta legalitas diperiksa. Catatan pending pada paragraf implementasi awal di bawah merupakan urutan historis, bukan status CI terakhir.

Pembaruan reminder berikutnya menggunakan `WBL_DEADLINE_REMINDER_DAYS=30,14,7,3,1,0`. Pengurusan dan masa berlaku legalitas dipisahkan. Dokumen legal tidak menghasilkan reminder ganda dari arsip umum. Reminder harian yang terlambat dan interval mendatang hanya ditujukan kepada administrator atau PIC yang mempunyai scope record. Kendaraan menggunakan `assigned_user_id`, legalitas menggunakan `responsible`, dan dokumen menggunakan `pic_id`; pengguna lain yang sekadar dapat membaca tidak ikut menerima. Migrasi 00052 menyediakan `wbl_notification_allowed` untuk daftar/pencarian notifikasi dan pemeriksaan ulang antrean email. Pencabutan izin sebelum pengiriman menghasilkan log `skipped`, tanpa koneksi SMTP. Penugasan historis stock opname tetap dapat melihat pemberitahuan pencabutannya. Seluruh migrasi dan tes Go/database pada PostgreSQL 17 baru lulus lokal; CI pembaruan reminder belum selesai.

Migrasi 00049 menyimpan metadata lokasi, versi, alasan dan histori yang tidak dapat ditimpa. `GET /api/v1/locations/metadata/options`, `POST /api/v1/locations/metadata`, serta `GET/PUT /api/v1/locations/{id}/metadata` dan endpoint `/history` dibatasi administrator. Form lokasi memakai React Hook Form, Zod, Coss combobox dan guard perubahan belum disimpan. Pemilihan lokasi aset menerima hierarki fleksibel melalui LocationPicker; perpindahan tetap melalui workflow mutasi.

Migrasi 00050 menambahkan snapshot asli dan perubahan legalitas berversi. `GET/POST /api/v1/legal/{id}/amendments` menerima koreksi atau perpanjangan dengan alasan, PIC aktif dan versi yang diharapkan. Dokumen terkait diperbarui dalam transaksi yang sama, tanpa menghapus versi file sebelumnya. Pengujian PostgreSQL mencakup konflik pembaruan dan histori yang dilindungi; Chromium telah menguji koreksi dan perpanjangan setelah refresh.

Migrasi 00051 menambahkan grant unit/departemen yang berversi melalui `GET/POST /api/v1/admin/users/{id}/access-scopes`. Akun baru tidak memiliki grant otomatis. Grant pengguna lama dimigrasikan dengan penanda `legacy` untuk mempertahankan kewenangan sebelumnya; administrator harus meninjau dan mempersempit grant tersebut sesuai penugasan nyata. Capability operasional tidak memberi izin koreksi finansial atau persetujuan khusus. Pencabutan berlaku pada permintaan berikutnya meskipun sesi belum berakhir. Penugasan maintenance dan stock opname tetap memberi akses terbatas sesuai workflow. Dokumen bersama hanya dapat dibaca bila seluruh aset terkait berada dalam cakupan; dokumen sensitif tetap dibatasi administrator.

Build React/Vue berhasil. Semua migrasi 00001–00051 berhasil pada cluster PostgreSQL 17 pengujian terpisah. `go test ./... -p 1 -count=1` dengan `DISPOSAL_TEST_DATABASE_URL` pada database baru berhasil, bukan hasil pengujian yang melewati integrasi. CI kini menjalankan semua tes database, menggantikan pemilihan beberapa tes lama. Chromium sudah membuktikan ledger izin, stock opname, rekonsiliasi, legalitas dan login kedua portal. Uji seluruh modul menemukan overflow select berisi nama unit/departemen panjang pada 390 px; lebar kontrol sudah dibatasi dan pengujian ulang masih berlangsung. Firefox/WebKit untuk perubahan baru, preview privat dan Delivery Gate keseluruhan belum dinyatakan lulus. Tidak ada migrasi perusahaan atau posting Accounting resmi.

Implementasi yang benar-benar dipakai:

| Referensi / dependency | Pemakaian di aplikasi | Lisensi |
|---|---|---|
| Coss UI | Field, combobox, checkbox, table, input, button, dialog dan komponen shell dari direktori `apps/workspace/src/components/coss` | MIT; salinan lisensi berada di direktori komponen |
| TanStack Table / pola Tablecn | `EnterpriseDataTable` mengelola visibility, sizing, selection dan state manual; server melakukan pencarian, filter, sort, count, pagination serta ekspor. Inventaris mempertahankan TanStack yang sudah ada. | MIT; dependency TanStack dipin melalui lockfile. Tablecn menjadi referensi pola, bukan paket runtime |
| React Hook Form / Zod / resolvers | Form operasional aset, pengajuan maintenance dan koreksi keuangan memiliki schema validasi serta status submit/dirty | MIT |
| React Dropzone | Pemilihan beberapa foto, drag/drop, batas MIME/ukuran/jumlah, antrean dan preview | MIT |
| Animate UI | Dialog/lightbox bukti menggunakan primitives dialog; zoom mempertahankan scroll native dalam viewport foto | MIT; lisensi terkait tercatat dalam `ANIMATE_UI_LICENSE.md` |
| Inspira UI | Komponen portal Vue yang telah diadaptasi tetap digunakan; tidak dilakukan migrasi framework | MIT; lisensi ada di direktori komponen portal |
| MapLibre GL JS / pola Mapcn | Peta lokasi menggunakan MapLibre, cluster, marker yang dapat diseret, popup dan coordinate editor. Tidak ada koordinat atau model bangunan fiktif. | MapLibre BSD-3-Clause; Mapcn MIT menjadi referensi pola komposisi |
| FullCalendar | Kalender bulan/minggu/hari/agenda membaca endpoint maintenance; tidak memakai plugin resource berbayar | MIT; plugin React/daygrid/timegrid/list versi kompatibel 6.1.22 |
| Dice UI | Komposisi timeline vertikal diadaptasi menjadi primitives WBL untuk aktivitas: item, avatar/dot, connector, judul, waktu dan diff. Urutan kronologis tetap berasal dari API, tanpa store registrasi orientasi yang tidak diperlukan. | MIT; atribusi dan lisensi di `components/dice/LICENSE`; sumber `docs/registry/bases/base/ui/timeline.tsx` |

Pola full-page record, breadcrumb, tab, konteks aksi dan form berkelompok diterapkan pada `AssetRecordPage`; ini merupakan implementasi WBL dengan komponen Coss, bukan pemasangan aplikasi React Admin atau Shadcn Admin. Cakupan seluruh referensi tambahan belum dinyatakan lengkap.

Grafik nilai buku menggunakan hasil jadwal API yang sama dengan tabel; konversi Number hanya menentukan posisi SVG, sedangkan nominal tetap string desimal database. Pemilihan periode lewat select mendukung keyboard dan menampilkan nominal serta beban sebenarnya. Garis tunggal memperjelas perubahan nilai tanpa grafik dekoratif. Status diproses ditentukan per aset/periode, bukan hanya checkpoint global; proyeksi, periode berjalan, kalkulasi historis dan periode terkunci ditampilkan terpisah. Ini tidak mengaktifkan posting jurnal.

`NavigationGuard` menggabungkan perubahan identitas, koreksi keuangan, pengajuan serta hasil maintenance. Navigasi sidebar, keluar akun, mutasi dan tombol kembali dalam aplikasi memakai dialog Coss/Animate UI; penyimpanan aktif mencegah perpindahan. History aset diberi indeks agar pembatalan browser Back mengembalikan entry edit tanpa membuang field. Pengunggahan foto tetap transaksi terpisah dan tidak dibatalkan oleh discard formulir. Tidak ada window.confirm/prompt yang ditambahkan. Reload penuh tetap mengikuti siklus dokumen browser, tanpa menjanjikan penyimpanan draft otomatis.

CI `47116961345` lulus Go/PostgreSQL/migrasi dan ketiga browser termasuk invoice privat serta verifikasi biaya. CI `47118235320` lulus backend, frontend, migrasi, Firefox dan WebKit tetapi Chromium masih menunggu dialog konfirmasi verifikasi. Penyimpanan status kini me-refresh pekerjaan, laporan dan notifikasi tanpa menunggu seluruh master/dashboard. Tes menunggu respons PATCH yang berhasil sebelum memeriksa hasil. Verifikasi perubahan ini masih menunggu CI berikutnya.

CI `47124433558` pada `2eb9d17` lulus seluruh job, termasuk migrasi 00045, template recurring idempoten, diff scope, pembuatan pengajuan melalui form, hasil inspeksi/biaya, pembatalan navigasi dirty form dan pemindaian QR di Chromium/Firefox/WebKit. Screenshot grafik aset 1366/390 px telah ditinjau. Kamera simulasi kini berada pada tab aktif dengan canvas yang benar-benar dirender; tidak ada pengujian QR yang dilewati.

Pusat laporan menambahkan katalog sesuai peran dan register server untuk aset, penyusutan, revaluasi, maintenance, biaya, disposal, stock opname, kendaraan, legalitas, mutasi dan dokumen. Filter tanggal mengikuti konteks jenis laporan. Periode nilai dipakai bersama `wbl_asset_movement` dan profil efektif; biaya tetap terpisah. XLSX mempertahankan cell nominal numerik; PDF memakai header multiline dan menolak hasil di atas 10.000 record secara eksplisit, sementara XLSX tetap mengekspor seluruh hasil sampai kapasitas workbook. Scope maintenance/stock opname dan klasifikasi dokumen memakai aturan endpoint sumber. Scope organisasi menyeluruh masih terbuka dan belum dinyatakan selesai.

Workspace maintenance kini memiliki tujuh tab berdasarkan pekerjaan: ringkasan, preventive, corrective, kalender, persetujuan, riwayat dan biaya. Pemisahan ini menggantikan penumpukan form, kalender dan seluruh tabel dalam satu alur vertikal. Ringkasan dihitung dari seluruh work order yang diizinkan, bukan daftar legacy 100 record. Register preventive/corrective dan antrian approver memiliki pembatasan server tersendiri. Nama aset membuka detail penuh. Perpindahan tab tetap memakai dirty-form guard.

### Migrasi dan kontrak yang ditambahkan

- 00031: capability dan lingkup persetujuan/verifikasi maintenance beserta keputusan independen.
- 00032: snapshot hasil perhitungan simulasi bulanan, kunci aset/periode dan checkpoint catch-up.
- 00033–00036: arsip dokumen, lease/attempt email, identitas deskriptif aset, koordinat tervalidasi dan histori.
- 00037: rencana/pengajuan pekerjaan dan rincian biaya numerik terpisah dari harga perolehan.
- 00038: baseline dan koreksi keuangan append-only; profil keuangan dibaca sesuai periode efektif.
- 00039: log eksekusi scheduler dan perlindungan biaya yang sudah diverifikasi.
- 00040: kunci idempotensi serta hash unggahan foto, tanpa menghapus file/bukti historis.
- 00041: indeks waktu unggah versi untuk navigasi arsip berdasarkan unggahan pertama.
- 00042–00044: subkategori/PIC dan mutasi unit, bukti maintenance privat beserta relasi biaya, notifikasi event yang ditujukan kepada aktor relevan.
- 00045: scope pekerjaan dan hasil inspeksi terstruktur; template rencana berulang mempertahankan scope, deskripsi, vendor dan prioritas. Revisi scope masuk diff audit serta menghapus persetujuan lama. Hasil inspeksi tidak otomatis mengubah kondisi master aset. Down migration menolak menghapus histori scope/hasil yang sudah terisi.

Kontrak baru meliputi `/assets/{id}/financial-summary`, `/assets/{id}/financial-corrections`, `/assets/{id}/history`, `/assets/{id}/maintenance`, `/maintenance/requests`, `/maintenance/work-orders/{id}/detail`, `/approval`, `/revision`, `/costs`, `/maintenance/calendar`, `/admin/maintenance-responsibilities`, `/admin/audit-feed`, `/admin/worker-status`, `/registers/{kind}`, `/locations/map` dan `/locations/{id}/coordinates`. Seluruh path memakai prefix `/api/v1` dan autentikasi yang sama. Endpoint register mengembalikan `items`, `total`, `page`, `page_size` dan `facets`; ekspor memakai `format=xlsx` serta filter yang sama. Tipe register yang sudah dihubungkan: maintenance, plans, incidents, notifications, users dan legal.

### Tim dan histori stock opname

Migrasi 00046 menambahkan penugasan beberapa petugas, pencabutan dengan histori tetap, revisi observasi dan event append-only. Petugas utama historis tidak diganti diam-diam. Helper `wbl_verification_assigned` dipakai pada sesi, hasil, foto privat, ekspor, histori aset dan ringkasan dashboard. Pengguna yang pernah menjadi anggota tim tidak dapat meninjau sesi sendiri setelah penugasannya dicabut.

Observasi yang sudah tersimpan membutuhkan `expected_revision` ketika diperbarui; konflik menghasilkan 409 agar form tidak menimpa hasil petugas lain. UI menyimpan versi ketika record dipilih atau kode inventaris dikenali, bukan mengambil versi terbaru saat submit. Progress dikelompokkan menurut lokasi snapshot. Penutupan sesi tetap tidak mengubah master aset; rekonsiliasi dan persetujuan perubahan master masih merupakan pekerjaan terpisah. Build React dan Go lokal lulus; pengujian PostgreSQL/browser perubahan ini masih menunggu CI.

### Konfigurasi scheduler dan pengamanan simulasi

Migrasi 00047 menghubungkan rekonsiliasi stock opname dengan perubahan operasional master. Petugas sesi selesai dapat mengajukan kondisi, lokasi atau penanggung jawab berdasarkan observasi dan foto yang dibekukan. Administrator yang pernah menjadi anggota tim tidak dapat menyetujui. Approval membandingkan versi master, menerapkan perubahan secara atomik dan menulis audit; perpindahan lokasi mencatat `transfers` dengan relasi pengajuan. Perubahan lintas unit tetap memakai workflow mutasi. Harga perolehan, nilai buku dan dasar penyusutan tidak diubah. Snapshot usulan, keputusan dan relasi foto dilindungi di database; rollback menolak penghapusan bukti. Integrasi/browser untuk perubahan ini masih pending.

Worker dapat dijalankan dengan `go run ./cmd/worker -once` dari `backend`, atau tanpa `-once` untuk interval satu menit. `WBL_MAINTENANCE_REMINDER_DAYS=30,14,7,3,1,0` mengatur interval pengingat; pekerjaan terlambat dideduplikasi per penerima/pekerjaan/status/tanggal. Pemohon, teknisi, approver atau verifier dipilih sesuai tahap dan capability. Run scheduler tercatat di `worker_executions`; antrean email memakai lease dua menit dan maksimum lima percobaan. Alamat di luar `DEMO_EMAIL_ALLOWLIST` dilewati. Kredensial SMTP tetap di environment.

`WBL_DEPRECIATION_PROCESSING=simulation` dan `WBL_FINANCIAL_CORRECTIONS=simulation` hanya diizinkan pada environment `local`, `preview` atau `management-demo`. Keduanya kosong secara default dalam `.env.example`. Koreksi pada periode terkunci/diproses, aset dengan revaluasi disetujui atau disposal aktif ditolak; proses penyesuaian Accounting lanjutan masih memerlukan kebijakan. Tidak ada posting jurnal resmi atau migrasi database perusahaan yang diaktifkan oleh pekerjaan ini.

### Bukti dan pekerjaan terbuka

CI `47070812729` memverifikasi koreksi berversi, penolakan akses staf, histori periode dan refresh formulir di tiga browser. CI `47071387639` memverifikasi penerima pengingat serta deduplikasi. CI `47074334597` memverifikasi tabel server dengan 230 record, ekspor pilihan, galeri aktif/arsip, zoom dan retry foto. CI `47074984339` menemukan benturan label kontrol kolom dengan field legalitas di WebKit; perbaikannya digabung dengan pengujian arsip terbaru dan belum diklaim lulus. Screenshot tiap run merupakan artefak CI. Semua perubahan ini masih di cabang PR #4.

Tersisa antara lain cakupan table/detail seluruh modul, bukti dan formulir maintenance lengkap, rekonsiliasi stock opname, scope organisasi menyeluruh, laporan lengkap, adapter WhatsApp, quarantine Office, provider tile yang disetujui, verifikasi preview privat serta Anti-Slop Delivery Gate keseluruhan produk. Keberhasilan checkpoint tidak berarti seluruh acceptance criteria selesai.

## Document archive implementation

- Coss UI Input, Button and Table reused for the archive explorer.
- Virtual folders group original document creation timestamps in Asia/Makassar. Objects are not moved.
- GET /api/v1/document-archive supports q, department, category, month, page and page_size. Results and folder counts are limited to documents visible to the authenticated role.
- Migration 00029 adds optional department metadata and folder query indexes without rewriting document IDs, expiry dates, numbers or stored files.
- Upload identity comes from authenticated document versions and document PIC metadata. The browser cannot supply an uploader name.
- Generic archive upload hides document number and expiry; asset-linked upload retains these fields for existing workflows.
- Archive search, reporter authorization and month validation are covered by PostgreSQL integration tests. Browser tests exercise search, reset, grid view and viewport widths 1366, 768 and 390 in the existing Chromium/Firefox/WebKit CI matrix.

## Design rationale

Folder navigation carries the archive hierarchy; the table emphasizes file names and provenance. Instrument Sans and existing WBL tokens preserve identity. Icons identify folders and files. Grid mode supports visual browsing while list mode exposes metadata. No new decorative images or fonts were introduced.

## Delivery status

Verified implementation commit: abf8ec9. GitHub Actions run 47031137048 passed frontend, backend, forward migrations and integration/browser tests in Chromium, Firefox and WebKit. Archive browser tests passed search, reset, grid switching and no page overflow at 1366, 768 and 390 pixels. The desktop and mobile Chromium archive screenshots were also visually inspected. Screenshot artifacts are attached to that CI run. Local Go tests and both React/Vue production builds passed. Vercel preview build passed; private preview database migration and authenticated public preview operation have not been certified.

The complete enterprise upgrade is still in progress. This change covers archive browsing and upload metadata. Asset detail URLs and edit pages, broader table upgrades, maintenance approvals and cost accounting, map coordinates, document rename/archive/version workflows, expanded audit feed and all requested accounting checks are not certified complete by this change. Anti-Slop Delivery Gate remains pending actual browser results and visual review; a successful build alone is not a visual pass.
