# PRD — Firestore Viewer Go (fire-mobile)

Terakhir diperbarui: 15 Desember 2026

## 1. Ringkasan Produk

Aplikasi web Go untuk melihat data Firestore Project `bizflow-dashboard-vlo72`.

Aplikasi punya dua tampilan:

- Halaman desktop di `/` untuk semua koleksi.
- Halaman HP di `/mobile` khusus koleksi `reports`.

Aplikasi sudah live di Vercel dan terbuka untuk publik.

- URL production: https://fire-mobile-psi.vercel.app
- Repo GitHub: https://github.com/ninofelino12/fire-mobile
- Proteksi deploy Vercel sudah dimatikan. Siapa saja dapat membuka URL di atas tanpa login Vercel.

Koleksi yang ada di Firestore: `device`, `items`, `mic`, `reports`.

## 2. Masalah yang Diselesaikan

Data Firestore sulit dibaca dalam bentuk JSON mentah.

Pengguna perlu lihat isi koleksi dengan cepat. Pengguna juga perlu lihat foto laporan di HP.

Aplikasi menampilkan data sebagai grid dan kartu. Foto tampil sebagai gambar, bukan teks panjang.

## 3. Pengguna Sasaran

- Pemilik project yang perlu cek isi Firestore.
- Pengguna HP yang perlu cek laporan di koleksi `reports`.

## 4. Fitur Desktop (`/`)

- Daftar koleksi tampil di panel kiri.
- Panel kiri ada di dalam menu hamburger.
- Tombol hamburger selalu terlihat, termasuk di desktop.
- Pengguna klik koleksi, lalu dokumen tampil di area utama.
- Dokumen tampil sebagai grid.
- Tidak ada garis antar baris.
- Grid dapat di-scroll ke bawah dan ke samping di dalam kartu.
- Tinggi dan lebar grid mengikuti layar monitor. Lebar halaman 100%.
- Header kolom tampil di baris atas yang berwarna lembut.
- Baris punya efek hover.
- Kolom `lat` dan `lng` disembunyikan dari tampilan.
- Kolom ID dokumen disembunyikan dari tampilan.
- Field data bernama `id` disembunyikan dari tampilan.
- Foto tampil sebagai gambar kecil. Pengguna dapat klik foto untuk lihat ukuran besar.
- Foto dideteksi dari dua bentuk:
  - Data gambar base64, contoh: `data:image/jpeg;base64,...`
  - URL gambar `http` atau `https` dengan akhiran `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.svg`, atau `.avif`.
- Tampilan mendukung mode gelap dari sistem. Tampilan punya batas sudut bulat dan bayangan halus.
- Tampilan responsif untuk HP. Menu hamburger tetap dipakai untuk pilih koleksi.

## 5. Fitur HP (`/mobile`)

- Halaman khusus HP.
- Halaman ini hanya tampilkan koleksi `reports`.
- Data tampil sebagai kartu, satu kartu per dokumen.
- Judul kartu diambil dari field `note`. Jika `note` kosong, judul tampil `Laporan`.
- Kolom `id`, `lat`, dan `lng` disembunyikan.
- Foto tampil sebagai gambar di dalam kartu. Pengguna dapat klik foto untuk lihat ukuran besar.
- Ada tombol `Muat ulang` untuk muat ulang data.
- Lebar konten dibatasi untuk layar HP dan dapat di-scroll ke bawah.

## 6. Data dan API

### 6.1 Route Halaman

| Route | Fungsi |
|---|---|
| `/` | Halaman desktop untuk semua koleksi |
| `/mobile` | Halaman HP khusus `reports` |
| `/healthz` | Cek sehat aplikasi. Balasan: `{"ok":true}` |

### 6.2 Route API

| Route | Fungsi |
|---|---|
| `/api/collections` | Balas daftar nama koleksi. Contoh: `{"collections":["device","items","mic","reports"]}` |
| `/api/documents?collection=<nama>&limit=<angka>` | Balas dokumen dari satu koleksi. Wajib isi `collection`. Batas `limit` 1 sampai 500. Default 100. Balasan berisi `collection`, `count`, dan `documents`. |
| `/api/mobile/reports?limit=<angka>` | Balas dokumen khusus koleksi `reports`. Route ini tidak terima nama koleksi lain. Batas `limit` 1 sampai 500. Default 100. |

Setiap dokumen di API berisi field `id` dan field `data`. Field `id` hanya ada di API. Tampilan menyembunyikan field ini.

Waktu Firestore diubah ke format teks RFC3339.

### 6.3 Contoh Field di Koleksi `reports`

- `accuracy`
- `createdAt`
- `device`
- `lat` — disembunyikan di tampilan, tetap ada di API
- `lng` — disembunyikan di tampilan, tetap ada di API
- `note`
- `photo` — berisi data gambar base64 JPEG
- `synced`
- `syncedAt`
- `userId`

## 7. Kebutuhan Teknis

- Bahasa: Go.
- Server: `net/http` bawaan Go. Tidak pakai framework web lain.
- Database: Firestore lewat library resmi Google Cloud.
- File env lokal: `.env` lewat library `godotenv`. File ini hanya untuk jalan di komputer lokal.
- Di Vercel, aplikasi baca env dari Project Settings. Aplikasi tidak baca file `.env` di Vercel.
- Notifikasi Discord hanya jalan di lokal saat aplikasi mulai. Di Vercel, notifikasi dilewati.
- Port lokal default: `8080`. Port di Vercel diatur oleh Vercel lewat env `PORT`. Jangan isi `PORT` manual di Vercel.
- Versi Go di `go.mod`: `1.26.0`.

## 8. Env yang Dibutuhkan

| Nama Env | Wajib | Keterangan |
|---|---|---|
| `FIREBASE_PROJECT_ID` | Ya | ID project Firestore. Boleh kosong jika ID sudah ada di service account JSON. |
| `FIREBASE_SERVICE_ACCOUNT_JSON` | Ya | Satu baris JSON service account dari Firebase Console. |
| `APP_NAME` | Tidak | Nama aplikasi. Default: `Firestore Viewer (Go)`. |
| `DISCORD_WEBHOOK_URL` | Tidak | Webhook Discord untuk notifikasi mulai di lokal. |
| `PORT` | Tidak | Diatur Vercel. Jangan isi manual di Vercel. |

Jangan tampilkan nilai env dan jangan commit file `.env` ke GitHub.

## 9. Deploy

- Platform: Vercel.
- File `vercel.json` pakai `framework: go` agar Vercel deteksi `main.go` di root.
- File `.vercelignore` cegah `.env`, binary `app`, log, dan folder `.vercel` ikut ter-upload.
- File `.gitignore` cegah `.env`, binary `app`, `app.pid`, log, folder `.vercel`, dan file `.env*` ikut ter-commit.
- Env wajib di Vercel sudah diisi untuk Production: `FIREBASE_PROJECT_ID` dan `FIREBASE_SERVICE_ACCOUNT_JSON`.
- Deploy production sudah berhasil. Setiap push ke cabang `main` di GitHub buat deploy baru secara otomatis.
- Panduan lengkap ada di `DEPLOY_VERCEL.md`.

### 9.1 Hasil Tes Production Terakhir

Dites pada 15 Desember 2026:

| Route | Hasil |
|---|---|
| `/healthz` | HTTP 200 |
| `/` | HTTP 200 |
| `/mobile` | HTTP 200 |
| `/api/mobile/reports?limit=2` | HTTP 200. Balas `collection: reports` dan `count: 2`. |
| `/api/collections` | HTTP 200. Balas `device`, `items`, `mic`, `reports`. |

## 10. Batasan yang Diketahui

- Aplikasi tidak punya login. Siapa saja yang punya URL dapat lihat data. Jangan bagikan URL ke orang yang tidak berhak.
- Aplikasi tidak punya fitur tambah, ubah, atau hapus data. Aplikasi hanya baca data.
- Aplikasi tidak punya pencarian. Pengguna hanya dapat pilih koleksi dan batasi jumlah lewat `limit`.
- Batas `limit` API adalah 500 dokumen per panggil.
- Foto hanya dideteksi dari data base64 dan URL gambar. Bentuk foto lain tampil sebagai teks.
- Tidak ada tes otomatis di repo ini. Tes dilakukan manual lewat build dan `curl`.

## 11. Rencana Berikutnya (Belum Dibuat)

- Tambah login agar URL aman dibagi.
- Tambah pencarian dan filter.
- Tambah halaman khusus untuk foto besar.
- Tambah tes otomatis untuk handler API.

## 12. File Penting

| File | Fungsi |
|---|---|
| `main.go` | Server HTTP, handler desktop, handler mobile, dan template halaman. |
| `go.mod` | Modul Go dan daftar library. |
| `vercel.json` | Konfigurasi Vercel. |
| `.vercelignore` | File yang tidak ikut ter-upload ke Vercel. |
| `.env.example` | Contoh isi env lokal. |
| `.gitignore` | File yang tidak ikut ter-commit ke GitHub. |
| `DEPLOY_VERCEL.md` | Panduan deploy ke Vercel. |
| `prd.md` | Dokumen ini. |
