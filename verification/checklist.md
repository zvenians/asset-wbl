# Checklist implementasi WBL

## Enterprise completion — cabang PR #4

Baseline `224bec4`; perubahan masih terisolasi pada `codex/enterprise-completion`. Belum merupakan sertifikasi delivery gate atau rilis produksi.

Migrasi 00055 menyimpan titik aktual aset dan revisinya tanpa mengubah master lokasi atau basis penyusutan. Detail aset memakai titik lokasi terdekat di hierarki jika titik aktual belum ditetapkan. Administrator dapat mencatat titik secara manual atau lewat GPS, membuka Google Maps, serta melepas titik dengan alasan. Staf hanya dapat membaca aset dalam cakupannya. Tes Go dengan PostgreSQL 17 baru lulus hingga migrasi 55, termasuk revisi kedaluwarsa, penolakan akses, audit, dan percobaan penghapusan histori. Alur Chromium lokal membuktikan koordinat dan tautan tetap benar setelah refresh dan titik kembali diwarisi setelah dilepas. Screenshot 1366 dan 390 px ditangkap oleh tes operasi. Migrasi 55 juga berhasil diterapkan pada database preview yang terisolasi.

CI 47280001293 menemukan akses snapshot nilai buku terlalu luas bagi pemohon disposal. Register kini memakai izin yang sama dengan detail. Nilai buku, biaya dan nilai snapshot terbatas pada Administrator atau Accounting yang berwenang dalam scope, sementara pemohon tetap dapat melihat estimasi dan hasil pengajuannya sendiri. Suite PostgreSQL baru lulus untuk register, laporan, dan tujuh skenario pengiriman SMTP, termasuk retry, pencabutan akses dan dua pekerja yang mengambil antrean bersamaan.

Mutasi, detail maintenance, dan riwayat pemeriksaan stock opname sekarang menampilkan referensi koordinat yang dapat dibuka tanpa meninggalkan pekerjaan. Referensi memakai izin dan sumber yang sama dengan detail aset. Tes operasi Chromium memeriksa ketiga titik masuk, termasuk tautan Google Maps melalui dialog mutasi di layar 390 px. Referensi stock opname menampilkan titik master saat dibuka, sedangkan riwayat observasi tetap tersimpan terpisah.

Commit `08479a4` lulus [matriks CI 47286535520](https://github.com/zvenians/asset-wbl/actions/runs/47286535520) di Chromium, Firefox, WebKit, PostgreSQL, Go, serta build React/Vue. Preview commit `d4f60ee` lulus alur ketiga role, foto privat, cutoff, revaluasi, maintenance sampai verifikasi, serta simpan dan lepas titik aset. Pembaruan notifikasi portal diuji terpisah di tiga browser lokal. Pelapor membuka hasil tinjauan dan status dibaca tetap tampil setelah refresh.

Untuk penyusutan, laporan tahunan menjumlahkan beban dari Januari sampai bulan terpilih, memisahkan beban tersimpan dan belum tersimpan, serta memakai nilai buku dari bulan penutup. Tes PostgreSQL mencakup bulan dengan snapshot, bulan tanpa snapshot, penolakan akses staf, serta ekspor. Register bulanan meminta 30 baris dari server per halaman sambil mempertahankan total penuh. Chromium lokal lulus uji pergantian halaman dan kesamaan total. CI 47287457396 mendeteksi perbedaan spasi DOM pada assertion total. Tes telah diperbarui untuk membandingkan setiap nilai yang dirender, dan pengujian ulang masih berjalan.

Preview `0b28b5d` lulus smoke Chromium untuk seluruh role, termasuk koordinat, laporan tahunan XLSX/PDF, biaya maintenance terverifikasi, serta status baca notifikasi corrective setelah refresh. Peta MapLibre juga diuji lokal dari build produksi dengan worker yang dibundel melalui Vite. Chromium membuktikan zoom sesuai hasil filter, popup titik tersimpan tanpa mengubah form, dan viewport 390 px tanpa overflow halaman. Tes peta berjalan pada job Chromium dan menyimpan screenshot desktop serta ponsel. Peta dasar pihak ketiga masih memerlukan persetujuan layanan.

Pengujian peta di preview menemukan bahwa klik bisa datang sebelum titik hasil filter selesai dirender. Kontrol zoom hasil filter sekarang menunggu worker dan frame MapLibre siap. Pengujian lokal kembali lulus untuk popup dan layout ponsel. Kotak masuk portal memakai 20 pesan per halaman. Jumlah belum dibaca mencakup semua pesan yang diizinkan. Tes PostgreSQL membuktikan dua halaman tanpa pengulangan, penolakan akses ke laporan pengguna lain, serta pengurangan penghitung setelah pesan ditandai dibaca.

[CI 47289710204](https://github.com/zvenians/asset-wbl/actions/runs/47289710204) lulus untuk `da5df92`, termasuk migrasi 00055 dan tiga browser. Smoke preview dengan kode aplikasi yang sama lulus di Chromium, Firefox dan WebKit. Pengulangan di WebKit juga menemukan perubahan yang diketik saat simpan pertama masih berjalan dapat tertimpa. Form identitas sekarang mengunci input sampai simpan selesai. Tes menahan PUT, memeriksa penguncian, melakukan simpan kedua dan memastikan data bertahan setelah refresh. Skenario tersebut dan rangkaian login WebKit lokal lulus.

Checkpoint lanjutan 4 Desember: register disposal memakai EnterpriseDataTable dengan filter, pagination/sorting server, tampilan tersimpan, pemilihan kolom dan ekspor XLSX/PDF sesuai scope. Tes PostgreSQL memeriksa draf privat, scope unit/departemen, nilai khusus Accounting, ekspor dan pencabutan izin. Alur draf–bukti–approval–realisasi lulus lokal pada Chromium, Firefox dan WebKit. Pergantian pengajuan sekarang menutup form lama selama permintaan baru dimuat. Pemeriksaan responsif menemukan ukuran minimum tab yang membuat halaman disposal melebar; kontainer diperbaiki dan rangkaian operasi Chromium melewati pemeriksaan 390–1920 px. CI baru masih perlu dikonfirmasi. Kegagalan CI `47265102000` berasal dari nama tab tes yang belum mengikuti pemisahan proyeksi/snapshot; tes kini membuka `Snapshot realisasi` tanpa mengurangi pemeriksaan nilai.

OpenAPI 3.0.3 tersedia pada `/api/v1/openapi.json`, dengan tes kecocokan route dan kontrak serta akses anonim melalui NewHandler. Pengiriman SMTP nyata ke Mailpit lokal menerima pesan simulasi hanya untuk `admin@demo.wbl.test`; database mencatat status `sent`, satu attempt dan log pengiriman. Tidak ada provider email berbayar atau pengiriman internet yang diaktifkan. Catch-up worker preview memproses 107 periode sampai November 2026 dan 24.450 snapshot aset; dua eksekusi ulang tidak menambah jumlah periode/snapshot. Seluruh proses tersebut memakai database demo terpisah dan mode simulasi.

Checkpoint 4 Desember 2026: baseline cabang `d25a8fb`, run [47169042422](https://github.com/zvenians/asset-wbl/actions/runs/47169042422), lulus semua job termasuk tiga browser dan migrasi 00048. Rekonsiliasi 00047 serta persetujuan sebelum aktivasi jadwal berulang sudah tercakup. Main dan database perusahaan tidak diubah.

Checkpoint `1e26024`, run [47222721420](https://github.com/zvenians/asset-wbl/actions/runs/47222721420), lulus seluruh job: React/Vue, Go dengan PostgreSQL nyata, migrasi 00049–00051, Chromium/Firefox/WebKit. Metadata lokasi, koreksi/perpanjangan legalitas, ledger izin, penolakan scope dan pencabutan sesi aktif telah diuji. Overflow inventaris akibat nama unit/departemen panjang pada 390 px diperbaiki. Screenshot lokasi, legalitas, scope dan seluruh workspace tersedia sebagai artefak; screenshot metadata lokasi, legalitas dan scope sudah diperiksa secara visual. Anti-Slop Delivery Gate seluruh produk tetap terbuka.

Perubahan berikutnya: reminder tenggat hanya ke administrator dan PIC yang masih berwenang, interval yang dapat diatur, keterlambatan, deduplikasi harian dan pemeriksaan ulang izin notifikasi/email (00052). Migrasi 00001–00052 serta semua tes Go dengan PostgreSQL baru lulus lokal. Pengujian mencakup PIC di luar scope, pengguna bukan PIC, dokumen arsip dan email antrean setelah pencabutan akses. CI perubahan ini masih pending.

Run reminder `47223678255` lulus backend, frontend dan migrasi, tetapi browser menemukan filter unit legalitas yang melebar pada 768 px akibat nama unit panjang. Komponen EnterpriseDataTable diperbaiki; rangkaian operasi Chromium lokal sesudahnya lulus seluruh modul termasuk laporan biaya. Pengujian tetap memeriksa overflow dan jumlah baris. Penyimpanan preview memakai namespace terpisah dengan penolakan operasi lintas namespace dan penerusan OIDC hanya ke HTTPS deployment sendiri; tes Go dan Node bridge lulus. Database cloud preview terpisah berhasil diisi migrasi 00001–00052 dan seed sintetis, memakai layanan Neon Free dan Blob privat yang telah tersedia. Environment khusus cabang PR #4 sudah dikonfigurasi; belum ada sertifikasi preview setelah login atau rilis main.

Run [47225519186](https://github.com/zvenians/asset-wbl/actions/runs/47225519186), commit `5a2520e`, lulus seluruh job termasuk tiga browser. Preview commit tersebut merespons `/health` 200 dan berhasil login Admin, Staf serta Pelapor. Foto aset privat berhasil diunggah, dibaca setelah refresh, serta ditolak bagi pelapor/tanpa sesi. Pengujian preview menemukan status sukses portal muncul sebelum foto selesai; source diperbaiki dengan penyelesaian setelah upload dan pemulihan tiket tertunda di sessionStorage. Uji baru memaksa unggahan gagal, refresh, pilih ulang foto, unggah kembali ke tiket yang sama, lalu memeriksa satu laporan dan foto setelah refresh. Chromium, Firefox dan WebKit lokal lulus; CI dan preview source perbaikan portal masih pending. SessionStorage hanya menyimpan identitas unggahan yang tertunda, bukan database laporan.

Run [47262017097](https://github.com/zvenians/asset-wbl/actions/runs/47262017097), commit `b9afca5`, lulus seluruh job sesudah penggabungan snapshot penyusutan, katalog demo dan ringkasan teks terbaru. Preview `asset-6n1koo7no-simatupangkevin9-5900s-projects.vercel.app` memakai database demo baru sampai migrasi 54 dan katalog lima unit aktif. Chromium, Firefox dan WebKit berhasil login ketiga role, memeriksa cutoff 14/15/16 serta pergantian tahun, koreksi Admin dan penolakan Staf, konsistensi nilai, revaluasi, filter dashboard, foto privat setelah refresh dan pengiriman laporan Vue dengan foto. Uji maintenance preview berikutnya menemukan validasi status berjalan sebelum otorisasi. Source kini memeriksa lingkup pekerjaan dan izin pelaksanaan sebelum transisi; tes PostgreSQL membuktikan penolakan 404 bagi pengguna di luar penugasan, 403 untuk pekerjaan belum disetujui, serta state tetap tidak berubah. Perubahan source ini belum dinyatakan terdeploy.

Preview commit `6a4e07f`, `asset-fi2kk6dr7-simatupangkevin9-5900s-projects.vercel.app`, lulus smoke Chromium yang diperluas sampai preventive dan corrective: pengajuan, larangan eksekusi/approval staf tanpa izin, persetujuan, pelaksanaan, invoice privat, biaya aktual, verifikasi independen dan histori biaya. Harga perolehan, nilai buku serta akumulasi aset tetap sama setelah biaya maintenance dicatat. Hasil terstruktur dan screenshot tersimpan di `verification/screenshots/preview/` yang diabaikan Git. Snapshot database perusahaan tidak disentuh.

Disposal kelompok: endpoint detail membatasi setiap anggota, jumlah progres dan bukti sesuai scope serta privasi draf. PostgreSQL menguji scope Accounting, penolakan staf biasa, unit/departemen lain, snapshot yang tidak dapat diubah dan pencabutan akses. Chromium lokal menguji membuka kelompok dua aset, detail anggota, kembali, serta lebar 1366/768/390 px. Screenshot desktop/mobile telah diperiksa. Proyeksi peninjauan dipisahkan dari snapshot realisasi final. Perubahan kelompok/Accounting ini belum dinyatakan lulus CI atau terdeploy.

Backup/restore: `backup-postgres.ps1` membuat custom-format dump di luar repo, tidak menimpa file, dan menjaga kredensial dari argumen CLI. `restore-demo-postgres.ps1` hanya menerima target demo kosong dan menolak environment produksi. Restore aktual PostgreSQL 17 berhasil dengan jumlah aset/work order/versi dokumen/koreksi 439/471/27/2 yang sama dengan sumber. Pengujian penolakan target berisi tabel dan environment produksi juga lulus. Backup isi object storage tetap merupakan prosedur terpisah; tidak ada restore perusahaan yang dilakukan.

Checkpoint stock opname: [47130135042](https://github.com/zvenians/asset-wbl/actions/runs/47130135042), commit `68b0e97`, lulus backend, React/Vue, migrasi 00046, PostgreSQL dan tiga browser. Tim tambahan, pencabutan akses, konflik dua penyimpan, histori dua versi dan progres lokasi telah diuji. Rekonsiliasi dengan persetujuan independen/migrasi 00047 sudah diimplementasikan; bukti PostgreSQL/browser masih menunggu run berikutnya.

Checkpoint berikutnya: [47124433558](https://github.com/zvenians/asset-wbl/actions/runs/47124433558), commit `2eb9d17`, lulus semua job (backend, frontend React/Vue, PostgreSQL, migrasi 00045, Chromium/Firefox/WebKit). Scope/rincian maintenance, hasil inspeksi, template berulang dan guard navigasi dirty form kini memiliki bukti integrasi. Pusat laporan sebelas jenis sedang ditambahkan; pengujiannya belum dinyatakan lulus.

Checkpoint 3 Desember 2026: run `47116961345` lulus migrasi 00031–00043, integrasi PostgreSQL dan Chromium/Firefox/WebKit termasuk invoice privat, biaya terverifikasi dan histori aset. Run `47118235320` menambahkan migrasi 00044/notifikasi event: Go/PostgreSQL/migrasi serta Firefox/WebKit lulus, Chromium menemukan proses dialog verifikasi yang menunggu refresh global. Refresh dipersempit dan pengujian kini memeriksa respons PATCH secara eksplisit. Grafik nilai buku/status per aset dan timeline Dice UI sudah diimplementasikan; build React/Vue dan Go lokal lulus, tetapi verifikasi browser perubahan terbaru masih pending. Tidak ada perubahan yang dinyatakan sudah live di main.

| Cakupan | Bukti aktual | Batas verifikasi |
|---|---|---|
| Nilai aset | Detail, register pergerakan, dashboard dan snapshot disposal memakai profil keuangan per periode serta `wbl_asset_movement`. Run [47070812729](https://github.com/zvenians/asset-wbl/actions/runs/47070812729), commit `c97ea9b`, lulus semua job. Koreksi admin, refresh formulir, penolakan staf, konflik revisi, histori periode sebelumnya dan proteksi lock telah diuji. | Koreksi aset yang telah direvaluasi atau memiliki disposal aktif ditolak sampai mekanisme penyesuaian Accounting disetujui. Rekonsiliasi seluruh laporan tetap terbuka. Posting resmi tidak diaktifkan. |
| Persetujuan maintenance | Capability approve/verify dibatasi unit/departemen; pemohon, teknisi dan verifikator dipisahkan. Run [47069808670](https://github.com/zvenians/asset-wbl/actions/runs/47069808670) lulus semua job, termasuk revisi/resubmit, pembatalan, penundaan, checklist wajib serta penolakan persetujuan setelah pembatalan. | Bukti sebelum/selama/sesudah pekerjaan dan seluruh interaksi formulir baru masih perlu diselesaikan. |
| Biaya maintenance | Run CI [47067479908](https://github.com/zvenians/asset-wbl/actions/runs/47067479908), commit `28b3b06`, lulus PostgreSQL, React/Vue, Go serta Chromium/Firefox/WebKit. Pengujian membuktikan subtotal numerik, retry tanpa duplikasi, verifikasi biaya dan nilai aset tetap. | Form rincian baru belum diuji seluruh interaksinya dalam browser. |
| Arsip, aktivitas, email | Pohon tahun/bulan, provenance versi, metadata/arsip privat, timeline terstruktur dengan redaksi, klaim email dengan lease dan attempt log sudah diuji pada CI cabang ini. | Validasi provider email eksternal dan dokumen Office dengan quarantine belum tersedia. |
| Koordinat dan kalender | Run CI [47066495215](https://github.com/zvenians/asset-wbl/actions/runs/47066495215) lulus tiga browser, termasuk penyimpanan koordinat, URL Google Maps, penolakan GPS dan kalender agenda. | Tidak ada tile provider komersial yang dikonfigurasi; fallback tanpa tile tetap dapat dipakai. Akses koordinat saat ini dibatasi administrator. |
| Detail aset | Nama inventaris membuka halaman detail; drawer dipertahankan sebagai pratinjau. Tab dokumen, stock opname dan revaluasi memakai endpoint berhalaman, dengan penolakan data finansial bagi staf. Run 47069808670 dan 47070812729 mencakup tab, foto utama, shell dan overflow 390–1920 px. Screenshot 1366 px telah diperiksa secara visual. | Penyatuan semua detail modul non-aset dan uji navigasi kembali dengan filter masih terbuka. |

Migrasi baru: 00031–00040 telah lulus CI, terakhir pada run [47074334597](https://github.com/zvenians/asset-wbl/actions/runs/47074334597). Tabel server telah diuji dengan 230 record dan ekspor lintas halaman/pilihan. Galeri aktif/arsip, pembesaran dan idempotensi unggahan juga lulus pada run tersebut. Migrasi 00041 serta filter arsip berdasarkan waktu unggahan pertama belum memiliki hasil CI. Perubahan register pengguna/legalitas ditemukan memerlukan pembedaan label kontrol di WebKit pada run 47074984339; perbaikannya belum diklaim lulus. Tidak ada migrasi ini yang dijalankan pada database perusahaan. Screenshot tiap run tersedia sebagai artefak workflow, termasuk keadaan sebelum/perubahan awal dari baseline dan screenshot sesudah pada cabang ini.

Kotak kosong menandai persyaratan yang masih memerlukan implementasi atau verifikasi menyeluruh. Bukti parsial tercatat pada checkpoint di bawah. Screenshot baru dihasilkan di `verification/screenshots/` dan tersedia sebagai artefak `wbl-browser-screenshots-*` pada workflow **Verify WBL Asset**, bukan sebagai file yang di-commit.


## Hasil pengujian perapian produk

Basis pekerjaan ini adalah `ecf6df7` pada PR #3. Migrasi maju kini mencapai **00028**. Tabel berikut mencatat cakupan yang berhasil diuji pada PostgreSQL 17 dan penyimpanan lokal privat dengan akun simulasi.

| Area | Hasil yang dapat diperiksa | Pekerjaan terbuka |
|---|---|---|
| Tampilan | Kedua aplikasi memuat Instrument Sans dan Source Code Pro lokal. Nilai rupiah, tab detail, panel keuangan, dan linimasa memakai pola bersama. Perbandingan visual dengan screenshot sebelum perubahan dipakai untuk mengoreksi susunan informasi dan angka. | Portal memakai NumberTicker Inspira untuk hitungan laporan dan menghormati reduced motion. Tersisa formulir lama, serta inspeksi detail di semua ukuran. |
| Dashboard dan register | Filter dimensi terpusat mengubah KPI dan seri pergerakan bulanan dengan bulan kosong. Register menyimpan tampilan pengguna. | Drill-down dan filter tabel aset terbaru, filter dan pagination server lintas register. |
| Stock opname | Chromium menguji snapshot tetap setelah penambahan aset, penugasan, pemindaian QR dari aliran video canvas di Chromium, penolakan izin kamera, input manual, temuan lokasi, tinjauan, foto privat per aset dengan deduplikasi dan penguncian pascatinjauan, serta unduhan PDF dan XLSX. | Uji kamera perangkat lapangan, rekonsiliasi ke proses perubahan aset dan rincian progres lokasi. |
| Legalitas dan lokasi | Pengujian membuat berkas legal properti, mengunggah dokumen privat, mengubah tahap dan memeriksa penolakan unduh sebagai staf. Pohon lokasi mendukung turunan. | Riwayat lengkap perpanjangan kendaraan dan pengujian pengingat pada scheduler yang terpasang. |
| Disposal | Chromium menguji pengajuan dua aset, konflik atomik, privasi draf, bukti, tinjauan aset, Accounting, persetujuan, realisasi, arsip serta ekspor PDF/XLSX. Hak keputusan dapat diberi batas unit dan departemen. | Review independen lintas semua peran nyata, cakupan organisasi di semua API, rekonsiliasi historis serta keputusan kebijakan WBL. |
| Operasi | Laporan insiden yang diterima dapat membuka formulir disposal dengan aset, jenis, uraian dan referensi asli. Penerima notifikasi review Accounting, persetujuan dan realisasi mengikuti hak keputusan dan lingkup aset. | Checklist pelaksanaan, bukti dan rujukan perawatan ke disposal, preferensi notifikasi, konfirmasi provider dan operasi worker. |
| Pemulihan | Latihan pg_dump/pg_restore ke database terpisah menghasilkan 433 aset, 42 permintaan disposal, 15 snapshot finansial dan 85 versi dokumen di sumber serta hasil pemulihan. 35 objek lokal cocok dengan SHA-256. 71 referensi pengujian tidak memiliki objek di direktori fixture ini. | Latihan kedua memakai fixture browser baru dan penyimpanan lengkap. Hasil pemulihan berisi 375 aset, 5 permintaan, 1 snapshot finansial, 1 foto pemeriksaan. Sembilan dari sembilan objek memiliki SHA-256 yang cocok. Durasi pemulihan di hosting tujuan belum diketahui. |
| Penerimaan | Tiga skrip Chromium berjalan pada server lokal. Register operasional diperiksa untuk overflow pada 1920, 1440, 1366, 1024, 768 dan 390 px. | Matriks CI dikonfigurasi untuk Chromium, Firefox dan WebKit. Unduhan mesin Playwright tambahan diblokir HTTP 403 di lingkungan lokal. Tersisa hasil CI lintas browser, audit keyboard dan kontras per alur, preview eksternal, provider, CI kepala cabang terbaru dan rilis. |

Bukti tersimpan dalam [uji operasi](operations_browser.py), [uji disposal](disposal_browser.py), [uji dashboard dan login](login_browser.py), [tes backend](../backend/cmd/api/disposal_integration_test.go) dan [arsip screenshot Chromium](https://github.com/zvenians/asset-wbl/tree/7cfa85e/verification/screenshots). Bagian A–L di bawah menyimpan checklist awal. Gerbang penerimaan produk dan produksi masih terbuka.

### Prosedur latihan pemulihan

1. Gunakan sumber simulasi terisolasi, hentikan perubahan selama penyalinan, dan siapkan database tujuan kosong serta direktori privat baru.
2. Simpan dump PostgreSQL format kustom dengan `pg_dump -Fc`. Salin direktori file privat atau cadangan objek berversi yang konsisten pada waktu yang sama. Batasi akses ke operator pemulihan.
3. Pulihkan dump dengan `pg_restore --exit-on-error` ke database tujuan. Bandingkan jumlah aset, permintaan disposal, snapshot dan versi bukti.
4. Untuk setiap referensi dalam `document_versions`, `disposal_photos` dan `verification_photos`, baca byte objek pada salinan penyimpanan, hitung SHA-256, lalu cocokkan dengan checksum database. Catat referensi yang hilang dan uji hak unduh staf pada lingkungan hasil pemulihan.
5. Simpan hasil latihan tanpa data privat. Hapus artefak sementara sesuai kebijakan retensi yang disetujui. Latihan lokal ini menggunakan direktori privat dan database uji terpisah.

## Checkpoint awal, sebelum perapian produk

Basis cabang PR #3 adalah `4f4a160`. Verifikasi lokal menggunakan PostgreSQL 17 baru, migrasi maju 00001–00020, penyimpanan file privat setempat, serta Chromium pada dua aplikasi. Data dan akun pengujian simulasi. Seluruh enam gerbang penerimaan masih terbuka.

| Area | Bukti saat ini | Sisa penerimaan |
|---|---|---|
| A–B | Select, Combobox, Field, Textarea, Scroll Area, Checkbox, Switch, Progress, Skeleton, Table dan Tabs berasal dari registry Coss. Login React memakai Fade Animate UI dan portal Vue memakai adaptasi BoxReveal Inspira. Pencarian global mengakses API. | Selesaikan adopsi komponen pada alur lama, navigasi aset, konteks unit dan pengujian keyboard lintas halaman. |
| C | Grafik perolehan/disposal memakai catatan bulanan aktual. Register aset, properti dan kendaraan mendukung sortir server, lebar kolom, pemilihan baris, kepadatan dan XLSX pilihan. | Hubungkan filter ke KPI dashboard utama, tambahkan verifikasi aset dan perluas pola register sesuai modul. |
| D–E | Draf per aset, bukti berversi, pemisahan pemohon/pemeriksa, persetujuan ulang saat dokumen berubah, dan snapshot final. Halaman Analisis menghitung menurut status, unit, alasan dan bulan pengajuan. | Pengajuan multi-aset, pemisahan pemeriksa aset/akuntansi/pejabat realisasi, cakupan organisasi, ekspor PDF dan XLSX disposal. |
| F | Realisasi mengambil nilai awal bulan dari fungsi pergerakan aset. PostgreSQL melindungi snapshot, versi dokumen, keputusan dan lampiran persetujuan dari perubahan. Pengujian mencakup periode terkunci. | Rekonsiliasi laporan historis dan ekspor, keputusan WBL tentang penyusutan bulan disposal, biaya, laba/rugi dan jurnal. |
| G | STNK dan BPKB memakai versi dan pratinjau privat per kendaraan. Klasifikasi insiden membedakan kehilangan dan kerusakan. Administrator dapat menonaktifkan akun, mengatur ulang kata sandi dan mencabut sesi. | Lengkapi inspeksi dan perawatan, dokumen legal properti, hierarki sampai ruangan, pengingat, peran granular dan laporan. |
| H–I | Transaksi keputusan disposal menghasilkan notifikasi dan antrean email. API ukuran unggah menyesuaikan transport. File privat diuji dengan data nyata simulasi. | Preferensi, cakupan semua pemicu, uji penyedia eksternal, distribusi worker, kebijakan karantina dan latihan pemulihan. |
| J–K | Modul register, disposal dan akuntansi dimuat saat dibuka. Chromium memeriksa dua login di enam lebar, pencarian, filter, ekspor, pergantian pengajuan saat upload dan alur sampai aset diarsipkan. | Jalankan sisa matriks peran, browser, aksesibilitas, kinerja, pemulihan upload dan konkurensi sebagaimana tercantum di bawah. |
| L | Cabang tujuan pekerjaan adalah `feat/wbl-asset-intelligence-disposal` pada PR #3. | Konfirmasi CI dan preview aktual, target merge dan otorisasi. Migrasi perusahaan, kredensial provider, dan produksi belum diverifikasi. |

**Bukti yang dapat dijalankan** ada di [uji browser login dan inventaris](login_browser.py), [uji browser disposal](disposal_browser.py), [pengujian integrasi Go](../backend/cmd/api/disposal_integration_test.go), dan [arsip tangkapan layar](https://github.com/zvenians/asset-wbl/tree/7cfa85e/verification/screenshots). Screenshot mewakili data simulasi yang tersedia pada saat pengujian. Draf pengguna lain dikecualikan dari jumlah analisis. Ringkasan finansial hanya menghitung snapshot yang tersedia dan hanya diberikan kepada administrator.

## WORKSTREAM A — COMPLETE UI FOUNDATION

This workstream is mandatory and must be completed before spending another development cycle exclusively on disposal.

### A1. Shared component library

Expand:
apps/workspace/src/components/coss/
Implement actual compatible Coss UI components for:
- [ ] Button and icon button.
- [x] Input and textarea.
- [x] Select and combobox.
- [ ] Checkbox and radio group.
- [x] Switch.
- [ ] Calendar and date picker.
- [ ] Date range selector.
- [ ] Dropdown menu.
- [ ] Context menu.
- [x] Tabs.
- [ ] Dialog.
- [ ] Alert dialog.
- [ ] Drawer and sheet.
- [ ] Accordion.
- [ ] Tooltip.
- [ ] Popover.
- [ ] Command palette.
- [x] Data table.
- [ ] Pagination.
- [x] Progress.
- [x] Skeleton.
- [ ] Toast.
- [ ] Avatar.
- [ ] Form validation.
- [ ] File upload.
Where a component is unavailable from Coss UI, use compatible Base UI primitives and build an equivalent following the same visual system.
Use a proper table engine such as TanStack Table where necessary.
Do not fabricate library component names.
Do not install unused components merely to increase adoption statistics.
Build shared reusable abstractions and migrate relevant existing pages to them.
For Vue, create native equivalents using the shared visual tokens, accessible interaction patterns, and appropriate Vue libraries.
Do not introduce competing visual systems.

### A2. Shared design tokens

Retain the established palette:
- [ ] Canvas: #F6F7F9
- [ ] Surface: #FFFFFF
- [ ] Secondary surface: #F0F2F5
- [ ] Border: #E5E7EC
- [ ] Graphite: #171B24
- [ ] Slate: #687386
- [ ] Primary cobalt: #3659D9
- [ ] Primary hover: #2948BE
- [ ] Soft accent: #EDF1FF
Retain:
- [ ] Geist Sans.
- [ ] IBM Plex Mono.
- [ ] Tabular financial numbers.
Remove inconsistent legacy colors, duplicated styling, conflicting spacing, and outdated component styling.
Do not return to green-dominant or excessive purple styling.
Use cobalt selectively.
Use semantic colors only for actual status.

### A3. Iconography

Use a consistent Lucide icon system.
Select distinct, meaningful icons for every module.
Use Animate UI animated icons where appropriate.
Maintain:
- [ ] Navigation icons: 20–22px.
- [ ] Action icons: 16–18px.
- [ ] Consistent stroke width around 1.7–1.8.
- [ ] Optical alignment.
- [ ] Proper active states.
- [ ] Accessible tooltips.
- [ ] Purposeful hover feedback.
Avoid decorative icon wrappers, random icon libraries, emojis, and oversized icons.

### A4. ActionDialog refinement

Continue the existing:
apps/workspace/src/components/ActionDialog.tsx
Replace remaining native select and textarea within ActionDialog with compatible shared components.
Add support for:
- [ ] Field-level validation.
- [ ] Required fields.
- [ ] Minimum and maximum lengths.
- [ ] Numeric input.
- [ ] Date input.
- [ ] Searchable asset and location selection.
- [ ] Accessible error messages.
- [ ] Destructive action confirmation.
- [ ] Loading and success feedback.
- [ ] Keyboard focus management.
Preserve the workflows already migrated from browser prompts.
Verify no native window.prompt(), window.confirm(), or window.alert() remains in application-owned interaction flows.

### Workstream A acceptance criteria

- [ ] Actual shared components are implemented and used.
- [ ] Existing functionality is preserved.
- [ ] React and Vue interfaces share one visual language.
- [ ] No unnecessary legacy component duplication.
- [ ] No regression in action dialogs.
Do not proceed with a superficial CSS-only implementation.

## WORKSTREAM B — IMMERSIVE LOGIN AND APPLICATION SHELL


### B1. Completely redesign login

Current workspace login is still a conventional visual area plus authentication form.
Replace it with a distinctive architectural editorial experience.
Requirements:
- [ ] Genuine authorized WBL/BSB architectural photography.
- [ ] Strong visual composition.
- [ ] Professional typography.
- [ ] Refined image masking.
- [x] Subtle motion.
- [x] Architectural image reveal.
- [ ] Animated but unobtrusive visual transitions.
- [x] Responsive composition.
- [x] Integrated authentication form.
- [ ] Premium first impression.
Use Animate UI for React interaction.
Use Inspira UI in the Vue portal and independently adapt appropriate immersive effects for React.
Do not simply add an animation to the existing login layout.
Do not use fake company photography.
Do not use generic centered login cards, excessive gradient backgrounds, glassmorphism, decorative particles, or random 3D objects.
Implement:
- [x] Show/hide password.
- [ ] Correct autofill behavior.
- [x] Accessible labels.
- [ ] Validation.
- [ ] Loading state.
- [ ] Authentication errors.
- [ ] Keyboard navigation.
- [ ] Session-expiry feedback.
Preserve real authentication.
Do not create fake SSO or password recovery controls.

### B2. Application shell

Rebuild the application shell following Rybbit's interaction and visual quality.
Implement:
- [x] Collapsible sidebar.
- [ ] Refined active navigation indicator.
- [ ] Contextual breadcrumbs.
- [ ] Business-unit context.
- [x] Global search.
- [x] Command palette.
- [x] Notifications.
- [ ] User profile.
- [ ] Responsive mobile navigation.
- [ ] Smooth transitions.
Organize routes logically.
Use the Asset menu to contain:
- [ ] Daftar Aset.
- [ ] Kategori Aset.
- [ ] Mutasi.
- [ ] Stock Opname / Verifikasi.
- [ ] Penyusutan.
- [ ] Revaluasi KJPP.
- [ ] Disposal.
- [ ] Riwayat Aset.
Keep building, vehicle, mapping, maintenance, reports, documents, and administration accessible through logical menu groups.
Do not create duplicate routes or empty menu items.
Apply permission-aware navigation.

### Workstream B acceptance criteria

- [ ] Actual screenshots of both login experiences.
- [ ] Desktop and mobile authentication tested.
- [ ] Clear visual distinction from the previous login.
- [ ] Navigation and search work.
- [ ] No fake or nonfunctional controls.

## WORKSTREAM C — RYBBIT DASHBOARD AND DATA WORKSPACES


### C1. Replace the old dashboard composition

Modify the existing Dashboard implementation in:
apps/workspace/src/main.tsx
and relevant stylesheet/component files.
Extract reusable analytics components into an appropriate module structure.
Do not retain the previous featured-property-centric composition as the main dashboard.
Build an analytics-first dashboard inspired by Rybbit.
Include:
- [ ] Integrated analytics toolbar.
- [ ] Date range selector.
- [ ] Business-unit selector.
- [ ] Category filter.
- [ ] Department filter.
- [ ] Status and condition filters.
- [ ] Contextual metric summaries.
- [x] Interactive main chart.
- [ ] Data breakdown panels.
- [ ] Financial distribution.
- [ ] Operational status summaries.
- [ ] Recent activity.
Display:
- [ ] Total active assets.
- [ ] Acquisition value.
- [ ] Book value.
- [ ] Accumulated depreciation.
- [x] Asset additions and disposals over time.
- [ ] Assets by category.
- [ ] Assets by business unit.
- [ ] Asset condition.
- [ ] Verification progress.
- [ ] Maintenance workload.
- [ ] Upcoming document deadlines.
- [ ] Disposal requests.
Only authorized users can view restricted financial information.

### C2. Real analytics backend

Build or extend backend analytics endpoints.
Filters must change actual query results.
Do not fabricate:
- [ ] Historical trends.
- [ ] Month-over-month comparisons.
- [ ] Percentage growth.
- [ ] Financial metrics.
- [ ] Asset quantities.
Use existing simulated database records.
If historical records are insufficient, display an appropriate empty state rather than inventing data.
Use suitable chart types:
- [x] Time series.
- [x] Stacked bar.
- [ ] Horizontal distribution.
- [ ] Financial comparison.
- [ ] Segmented progress.
Provide contextual tooltips, interactive legends, and meaningful drill-down.

### C3. Master data redesign

Migrate master data pages to reusable data workspace components.
Implement:
- [ ] Server-side search.
- [ ] Sorting.
- [ ] Filtering.
- [ ] Pagination.
- [ ] Column visibility.
- [ ] Column resizing.
- [ ] Pinned columns.
- [ ] Row selection.
- [ ] Bulk actions.
- [ ] Saved views.
- [ ] Density control.
- [ ] Expandable records.
- [ ] Contextual menus.
- [ ] Quick preview drawer.
- [ ] Import and export.
Apply to relevant asset, vehicle, building, document, maintenance, disposal, and accounting registers.
Do not force identical layouts on modules with different workflows.
Ensure readability at 1366 × 768 and browser zoom 100%.

### Workstream C acceptance criteria

- [ ] Dashboard is recognizably Rybbit-inspired.
- [ ] Global filters affect database queries.
- [ ] Charts are interactive and data-backed.
- [ ] Master data is visually and functionally improved.
- [ ] No fabricated analytics.
- [ ] Browser screenshots prove actual implementation.

## WORKSTREAM D — DISPOSAL CRITICAL FIXES

Continue existing files:
apps/workspace/src/disposal.tsx
backend/cmd/api/disposal.go
backend/cmd/api/disposal_photos.go
backend/cmd/api/disposal_integration_test.go
backend/cmd/api/disposal_photos_test.go
backend/migrations/00009_disposal_requests.sql
backend/migrations/00010_disposal_accounting.sql
backend/migrations/00011_disposal_details.sql
backend/migrations/00012_disposal_photos.sql
Do not delete the existing implementation.
Use safe forward migrations beginning with the next available migration number.

### D1. Fix realization without required evidence

Current transitionDisposal() can complete a disposal without actual realization documents or photos.
Implement backend-enforced realization evidence requirements.
Requirements depend on disposal method:
- [x] Destruction: relevant destruction report and applicable photographic evidence.
- [x] Sale: transaction documentation and applicable handover evidence.
- [ ] Transfer outside company: handover documentation.
- [x] Missing asset: validated loss documentation without requiring impossible physical photographs.
- [x] Other method: configurable supporting documentation.
Require proper evidence before marking the asset disposed.
Permit documented exceptions only through an explicitly authorized workflow.
Do not rely on frontend validation alone.
Approval must not archive an asset.

### D2. Immutable document version history

Current disposal_request_documents references document_id.
Implement immutable attachment version references.
Each evidence attachment must preserve:
- [x] Document ID.
- [x] Document version ID.
- [x] Evidence category.
- [x] File checksum.
- [x] Uploaded by.
- [x] Upload timestamp.
- [x] Relevant workflow stage.
When an approved document is replaced, the historical approval must retain the exact version that was reviewed.
Preview and download from disposal history must retrieve that exact version, not automatically retrieve the newest document version.
Preserve existing attachment relationships during migration.
If a historical approved version cannot be reconstructed reliably, flag it for review rather than inventing its original version.
Material evidence changes after approval must trigger appropriate re-review.

### D3. Fix authorization consistency

Do not rely solely on staff() checks for all disposal operations.
Implement a centralized permission policy for:
- [ ] Listing disposal requests.
- [ ] Viewing request details.
- [ ] Viewing evidence.
- [ ] Uploading evidence.
- [ ] Editing drafts.
- [ ] Submitting.
- [ ] Verifying.
- [ ] Reviewing financial information.
- [ ] Approving.
- [ ] Rejecting.
- [ ] Requesting revision.
- [ ] Realizing disposal.
- [ ] Downloading attachments.
Apply ownership and organizational scope according to the approved permission configuration.
Ensure UI available actions are generated from or aligned with backend policy.
Fix mismatch where UI hides self-review actions but backend allows them.
Prevent self-approval.
Allow administrators who are applicants to revise, resubmit, and cancel their own eligible requests.
Do not permit an administrator to bypass approval through direct API calls.

### D4. Fix incident classification

Introduce explicit incident types for:
- [x] Damage.
- [x] Loss.
- [x] Other relevant incidents.
Do not treat every incident as a damage report.
Migrate existing records conservatively.
Do not automatically classify ambiguous historical records as loss.
Require the correct incident type and corresponding evidence category.
For damaged assets, require appropriate damage evidence.
For missing assets, require a loss report without requiring nonexistent asset photographs.

### D5. Fix photo upload progress and state isolation

Current uploadPhotos() changes photoFiles while reporting progress against photoFiles.length.
Fix progress using an immutable initial total.
Maintain:
- [x] Original batch total.
- [x] Successfully uploaded count.
- [x] Failed count.
- [x] Pending count.
- [x] Individual file status.
Support retry only for failed files.
Prevent duplicate uploads.
Reset file selection, captions, progress, errors, and temporary upload state when switching between requests.
Isolate asynchronous responses using request identifiers or abort controllers.
Prevent data from a previous request from replacing the current request's evidence state.
Prevent stale evidence from being submitted to the wrong disposal.
Apply equivalent isolation to direct document upload state.

### D6. Improve evidence gallery

Current gallery downloads every full-resolution image before displaying the gallery.
Replace this with:
- [x] Thumbnail-first rendering.
- [x] Lazy loading.
- [x] Individual error handling.
- [x] Controlled concurrency.
- [x] Full-resolution loading on demand.
- [x] Keyboard navigation.
- [x] Escape-to-close.
- [ ] Focus management.
- [ ] Accessible image descriptions.
- [x] Optional captions.
- [x] Download original evidence according to permission.
Preserve original evidence files.
Clean up object URLs when closing or switching records.
A single failed image must not prevent all other images from being displayed.

## WORKSTREAM E — COMPLETE DISPOSAL FUNCTIONALITY


### E1. Draft and multi-asset support

Implement:
- [x] Create draft.
- [x] Edit draft.
- [x] Save and resume.
- [x] Submit draft.
- [x] Single-asset request.
- [ ] Multi-asset request.
- [ ] Per-asset evidence.
- [ ] Per-asset accounting information.
- [ ] Per-asset realization outcome where needed.
Preserve existing single-asset requests through backward-compatible migration.
Prevent duplicate active requests through database constraints and transaction-safe validation.
Do not allow race conditions to create two active disposal requests for the same asset.
Users must be able to attach photos and documents before submitting the completed request.

### E2. Approval workflow

Implement a configurable state machine supporting:
Draft → Submitted → Asset Verification → Accounting Review when required → Pending Approval → Approved → Pending Realization → Completed.
Also support:
- [ ] Revision.
- [ ] Rejected.
- [ ] Cancelled.
Implement configurable responsibilities:
- [ ] Applicant.
- [ ] Asset verifier.
- [ ] Accounting reviewer.
- [ ] Approver.
- [ ] Realization officer.
- [ ] System administrator.
Do not invent official WBL approval policy.
Provide a clearly identified demo configuration until company approval rules are established.
Validate all transitions server-side.
Record every decision and actor in an immutable audit trail.

### E3. Document and photo upload experience

Provide a unified evidence workspace directly within disposal.
Implement:
- [x] Drag-and-drop.
- [x] Multiple document selection.
- [x] Multiple photo selection.
- [x] Mobile camera capture.
- [x] Upload queue.
- [x] Upload progress.
- [x] Per-file validation.
- [ ] Retry failed uploads.
- [ ] Preview.
- [ ] Download.
- [ ] Categories.
- [ ] Version history.
- [ ] Individual photo captions.
Support:
- [ ] PDF.
- [ ] JPEG.
- [ ] PNG.
- [ ] DOC and DOCX when safe validation and storage handling are implemented.
Do not attempt unsafe inline rendering of Office files.
Add an explicit evidence purpose to photos:
- [ ] Damage evidence.
- [ ] Inspection evidence.
- [ ] Inventory identification.
- [ ] Pre-disposal condition.
- [ ] Realization evidence.
Connect existing report photographs and disposal photographs logically.
Reuse existing files without duplicating storage unnecessarily.

### E4. Disposal detail workspace

Create a complete detail experience with:
- [ ] Request identity.
- [ ] Selected asset or assets.
- [ ] Applicant.
- [ ] Unit and department.
- [ ] Current workflow stage.
- [ ] Incident history.
- [ ] Documents.
- [ ] Photo gallery.
- [ ] Verification history.
- [ ] Accounting information.
- [ ] Approval decisions.
- [ ] Realization information.
- [ ] Activity timeline.
Use tabs or contextual panels rather than a single excessively long form.
Use Coss UI throughout.

### E5. Disposal dashboard and export

Build a dedicated analytics workspace using Rybbit's visual language.
Include:
- [x] Total requests.
- [x] Drafts.
- [ ] Pending verification.
- [ ] Pending Accounting review.
- [ ] Pending approval.
- [x] Returned requests.
- [x] Approved requests.
- [x] Pending realization.
- [x] Completed disposals.
- [x] Rejected requests.
- [x] Disposal by business unit.
- [x] Disposal by reason.
- [x] Disposal by period.
- [x] Financial disposal summaries.
Provide:
- [x] Date range filters.
- [x] Unit filters.
- [x] Reason filters.
- [x] Status filters.
- [x] Search.
- [ ] Sorting.
- [x] Pagination.
- [ ] Excel export.
- [ ] Professional PDF export.
Do not display fabricated statistics.

### Workstreams D and E acceptance criteria

The disposal workflow must work through actual browser interactions and backend APIs.
Required documents and evidence must be enforced.
Historical approvals must remain immutable.
Unauthorized users must not bypass restrictions.
The asset remains active before realization.
After completed realization, preserve inventory number, history, documents, financial information, and audit records.
Never hard-delete disposed assets.

## WORKSTREAM F — ACCOUNTING INTEGRATION

Maintain the existing WBL depreciation commencement rule:
- [ ] Acquisition dates 1–15: current month.
- [ ] Acquisition dates 16–end of month: following month.
Preserve existing category configuration and approved accounting values.
Implement an immutable financial snapshot for each completed disposal.
Include:
- [ ] Original acquisition value.
- [ ] Depreciation basis.
- [ ] Accumulated depreciation.
- [ ] Applicable revaluation adjustment.
- [ ] Book value at effective disposal date.
- [ ] Residual value.
- [ ] Actual proceeds.
- [ ] Disposal costs.
- [ ] Gain or loss where supported by approved policy.
- [ ] Effective date.
- [ ] Accounting policy version.
Do not stop depreciation when a request is merely submitted or approved.
Respect the effective disposal date and approved cutoff policy.
Prevent changes to locked accounting periods.
Verify historical depreciation reports remain consistent.
Do not invent official accounting journal rules.
If the exact WBL disposal-month policy remains unconfirmed, implement a configurable simulated policy, label it clearly, and prevent unapproved production accounting treatment.
Preserve revaluation as a separate module.
Ensure dashboard, disposal reports, depreciation reports, and exports use consistent financial calculations.

## WORKSTREAM G — COMPLETE OTHER APPLICATION WORKFLOWS

Complete the outstanding features from previous instructions without unnecessarily rebuilding modules that already work.

### G1. Damage reporting and maintenance

Connect:
Damage Report → Inspection → Corrective Work Order → Repair → Verification → Resolution or Disposal.
Provide a direct Ajukan Disposal action from the relevant incident or maintenance detail.
Automatically carry over:
- [ ] Asset identity.
- [ ] Incident details.
- [ ] Inspection results.
- [ ] Photos.
- [ ] Supporting documents.
- [ ] Maintenance history.
Do not ask users to enter the same data twice.
Keep asset condition and lifecycle status separate.
Complete preventive schedules, assignments, checklists, reminders, and completion evidence.

### G2. Land and buildings

Complete property legal-document workflows.
Include:
- [ ] Property identity.
- [ ] Land area.
- [ ] Location.
- [ ] Processing dates.
- [ ] Responsible person.
- [ ] Legal document status.
- [ ] Supporting files.
- [ ] History.
- [ ] Deadline reminders.

### G3. Vehicles

Implement direct vehicle-linked:
- [x] STNK upload.
- [x] BPKB upload.
- [x] Private preview.
- [x] Document versioning.
- [x] Renewal dates.
- [x] Renewal history.
- [x] Reminders.

### G4. Asset mapping

Maintain accurate hierarchy:
Business Unit → Building → Floor → Room → Asset.
Improve filtering, contextual detail, asset counts, and distribution visualization.
Use an actual authorized masterplan where available.
Do not invent coordinates or building geometry.

### G5. User management

Complete:
- [x] Account activation/deactivation.
- [ ] Secure password reset.
- [x] Role assignment.
- [ ] Granular permissions.
- [x] Session revocation.
- [x] Administrative audit history.
Prevent deactivated accounts from using existing sessions.

### G6. Document center and reports

Implement consistent document management and professional Excel/PDF reports.
Connect documents to the relevant assets, vehicles, buildings, incidents, maintenance requests, and disposal requests.
Apply private access and document versioning.
Do not create duplicate document records without a functional need.
RFID remains a future development item if the project is approved. Do not introduce fake RFID functionality.

## WORKSTREAM H — NOTIFICATIONS AND EXTERNAL PROVIDERS

Implement notifications for:
- [x] Expiring documents.
- [x] Vehicle renewals.
- [ ] Preventive maintenance.
- [ ] Damage reports.
- [ ] Work order assignments.
- [ ] Disposal verification.
- [ ] Accounting review.
- [ ] Pending approval.
- [x] Revision requests.
- [x] Disposal realization.
Support:
- [ ] In-app notifications.
- [ ] Email.
- [ ] Optional WhatsApp provider integration.
Use an outbox or equivalent durable mechanism for notification events.
Implement:
- [ ] Idempotency.
- [ ] Deduplication.
- [ ] Retry.
- [ ] Delivery status.
- [ ] Error handling.
- [ ] User notification preferences.
WhatsApp requires an external paid service. Make it configurable and optional.
If provider credentials are unavailable, implement the adapter, configuration, and explicit test mode.
Do not claim actual external delivery without provider confirmation.
Do not assume a persistent background worker is running within a serverless Vercel deployment.
Use a compatible scheduled or external worker architecture.

## WORKSTREAM I — SECURITY, STORAGE AND DATA PROTECTION

The repository is currently public and must not contain real WBL operational data.
Preserve the simulated database.
Do not upload actual company data.
Implement or verify:
- [ ] Authentication.
- [ ] Server-side authorization.
- [ ] Granular permissions.
- [ ] Session revocation.
- [ ] Login rate limiting.
- [ ] Input validation.
- [ ] Transaction safety.
- [ ] Parameterized queries.
- [ ] Security headers.
- [ ] Private attachment handling.
- [ ] Appropriate audit logging.

### File storage

Preserve the durable private storage requirement.
Do not use Vercel temporary filesystem for permanent documents.
Verify actual upload limits across frontend, backend, storage provider, and hosting platform.
Do not advertise a 20 MB upload limit if the deployed transport cannot support it.
Use compatible authenticated direct-to-storage or resumable upload mechanisms when necessary.
Implement file extension, MIME type, signature, size, and ownership validation.
Validate image structure and reasonable pixel dimensions.
Implement malware scanning or an explicit quarantine/restriction policy.
Office files must not be treated as safe merely because their filename ends in DOCX.
Use private storage and permission-aware download endpoints.
Ensure cleanup of failed or abandoned uploads.

### Environment separation

Maintain:
- [ ] Development.
- [ ] Preview.
- [ ] Management demo.
- [ ] Production.
Use separate databases and storage namespaces where appropriate.
Never use dummy accounts as production company credentials.
Prepare backup and recovery procedures.
Do not migrate the application to Oracle Cloud or modify repository visibility without the necessary authorization.
Provide deployment readiness documentation for a secure future company environment.

## WORKSTREAM J — ANIMATION, ACCESSIBILITY AND PERFORMANCE

Expand Animate UI beyond the existing command palette, navigation icons, and ActionDialog.
Use compatible implementations for:
- [ ] Sidebar transitions.
- [ ] Tabs.
- [ ] Drawer transitions.
- [ ] Dialogs.
- [ ] Dropdowns.
- [ ] Context menus.
- [ ] Accordions.
- [ ] KPI transitions.
- [ ] Progress indicators.
- [ ] Upload feedback.
- [ ] Table row expansion.
- [ ] Page transitions.
Expand Inspira UI beyond the existing BlurReveal component.
Use it meaningfully in the Vue portal, login experience, and appropriate visual showcases.
Do not add decorative motion to every element.
Animation must not block user interaction.
Respect reduced-motion preferences.
Use GSAP and Lenis only where they provide a clear benefit.
Do not apply smooth scrolling to operational data grids or modal scroll containers.
Optimize:
- [ ] Route-based code splitting.
- [ ] Lazy loading.
- [ ] Image loading.
- [ ] API request deduplication.
- [ ] Search debouncing.
- [ ] Query caching.
- [ ] Chart rendering.
- [ ] Gallery memory usage.
- [ ] Responsive layout.
Test at:
- [ ] 1920px.
- [ ] 1440px.
- [ ] 1366px.
- [ ] 1024px.
- [ ] 768px.
- [ ] 390px.
Use natural Bahasa Indonesia throughout.
Avoid generic AI interface copy, excessive uppercase headings, repeated marketing phrases, unnecessary badges, and repetitive card grids.

## WORKSTREAM K — MANDATORY TESTING

Preserve the existing successful GitHub Actions workflow.
Extend it with relevant tests.

### Backend integration tests

Required scenarios:
- [x] 1. Create and edit disposal draft.
- [ ] 2. Multi-asset disposal.
- [x] 3. Concurrent duplicate disposal attempts.
- [x] 4. Valid damage report.
- [x] 5. Valid loss report.
- [ ] 6. Incorrect incident classification.
- [x] 7. Incorrect evidence category.
- [x] 8. Upload without permission.
- [x] 9. Download without permission.
- [x] 10. Self-approval prevention.
- [ ] 11. Admin applicant revision.
- [x] 12. Invalid workflow transition.
- [ ] 13. Approval without mandatory evidence.
- [x] 14. Realization without required evidence.
- [x] 15. Successful documented realization.
- [x] 16. Immutable approved document version.
- [x] 17. Replacement evidence requiring re-review.
- [x] 18. Financial snapshot consistency.
- [x] 19. Locked accounting period rejection.
- [ ] 20. Historical asset register consistency.

### Actual file integration tests

Use a test storage environment.
Test real files rather than only inserting fake storage keys into database fixtures.
Verify:
- [x] Upload multiple valid files.
- [x] File content validation.
- [x] Incorrect file extension.
- [ ] Invalid file signature.
- [x] Oversized file.
- [x] Unauthorized access.
- [x] Successful download.
- [x] Original file checksum.
- [ ] Upload interruption.
- [ ] Retry failed upload.
- [x] Cleanup on database failure.
- [ ] Concurrent upload limits.

### Playwright browser tests

Install and configure Playwright or another compatible browser testing framework.
Use a disposable demo database.
Test actual user flows for:
- [x] Login.
- [x] Global search.
- [x] Dashboard filtering.
- [ ] Asset creation.
- [ ] Asset editing.
- [ ] Mutasi.
- [x] Document upload.
- [x] Multiple photo upload.
- [x] Photo gallery.
- [ ] Incident reporting.
- [ ] Maintenance.
- [x] Disposal draft.
- [x] Disposal submission.
- [ ] Asset verification.
- [ ] Accounting review.
- [x] Approval.
- [ ] Rejection.
- [ ] Revision.
- [x] Realization.
- [x] Archived asset.
- [x] Export.
- [ ] Role permissions.
- [x] Mobile interaction.
Specifically test switching between disposal requests during upload to prevent stale state.
Test opening a photo gallery when one file is unavailable.
Do not run destructive tests against a company production database.

### Visual verification

Capture actual screenshots of:
- [x] Workspace login.
- [x] Vue reporting portal login.
- [x] Dashboard.
- [x] Master asset table.
- [x] Asset detail.
- [x] Disposal dashboard.
- [x] Disposal form.
- [x] Evidence uploader.
- [x] Approval timeline.
- [x] Photo gallery.
- [x] Mobile interfaces.
Use anti-slop during visual refinement.
Fix layout overflow, alignment, typography, focus states, inconsistent spacing, and unusable controls.
Do not substitute design reference images for actual application screenshots.

## WORKSTREAM L — DELIVERY AND DEPLOYMENT

Continue the existing feature branch.
Use meaningful commits per completed workstream.
Push validated changes.
Update Pull Request #3.
The current main branch remains behind the feature branch. The repository default branch is still master.
After mandatory requirements and tests pass:
- [ ] Confirm the intended merge target.
- [ ] Ensure main contains the validated application.
- [ ] Merge only with appropriate authorization.
- [ ] Set the correct production branch when authorized.
- [ ] Verify actual Vercel deployment environment.
- [ ] Apply required migrations through a safe process.
- [ ] Verify persistent database connectivity.
- [ ] Verify private storage configuration.
- [ ] Verify application API.
- [ ] Verify login.
- [ ] Verify critical asset and disposal workflows.
- [ ] Check runtime errors.
Distinguish preview deployment from production deployment.
Do not claim production success based only on a GitHub Vercel success status.
Do not deploy unfinished or unapproved accounting behavior into actual company production.

## IMPLEMENTATION COMPLETION GATES

Gate 1 — Design foundation:
Coss UI, shared tokens, iconography, and reusable action components are implemented and tested.
Gate 2 — Visual transformation:
Immersive login, Rybbit application shell, dashboard, and data workspaces are visibly redesigned.
Gate 3 — Disposal correctness:
All critical fixes, evidence handling, permissions, draft workflow, realization, and accounting integration are implemented and tested.
Gate 4 — Remaining modules:
Building, vehicles, maintenance, documents, user management, mapping, reports, and notification gaps are resolved.
Gate 5 — Product quality:
Animations, responsive layouts, accessibility, security, and actual browser tests are completed.
Gate 6 — Delivery:
Validated commits, PR status, migration status, and actual deployment status are documented.
Do not mark a gate completed if material acceptance criteria are missing.
Do not silently skip gates.


### Maintenance kendaraan dan arsip dokumen

- Migrasi 00056 dan pengujian PostgreSQL lokal memeriksa ambang 999, 1.000, dan 3.100 km, termasuk putaran worker berulang pada odometer yang sama. Jadwal kilometer menghasilkan pengajuan pekerjaan untuk persetujuan.
- Uji interaksi arsip menggunakan respons API simulasi untuk memeriksa pemilihan beberapa file, pembatalan, dan kegagalan parsial. Otorisasi dan penyimpanan berkas dicakup terpisah oleh pengujian integrasi backend.
- Preview e9efd1c memuat style Liberty dan tile vektor OpenFreeMap setelah login admin. Atribusi OpenStreetMap terdeteksi di peta. Konfigurasi hanya berlaku untuk preview branch pengembangan.
