# Deploy ke Vercel (Go)

Proyek ini pakai Go Framework Preset Vercel. Vercel deteksi `go.mod` dan `main.go` di root, lalu jalankan server di `PORT` dari env.

## File

- `main.go` — server HTTP. Sudah dengar di `PORT`.
- `vercel.json` — `framework: go`. Vercel deteksi server Go dari `go.mod` dan `main.go` di root.
- `.vercelignore` — cegah `.env`, binary `app`, dan log ikut ter-upload.
- `.env.example` — daftar env yang perlu diisi.

## Env di Vercel

Buka Project > Settings > Environment Variables. Tambah untuk Production (dan Preview jika perlu):

| Nama | Isi |
|---|---|
| `FIREBASE_PROJECT_ID` | Project ID Firestore. Boleh kosong jika ada di service account JSON. |
| `FIREBASE_SERVICE_ACCOUNT_JSON` | Satu baris JSON service account. Ambil dari Firebase Console > Project settings > Service accounts > Generate new private key. Tempel sebagai **satu baris**. |
| `APP_NAME` | Nama aplikasi. Contoh: `Firestore Viewer (Go)` |
| `NEON_DATABASE_URL` | Opsional. Connection string Neon (`?sslmode=require`) untuk `/api/sync` ke skema `logger`. File `.env` lokal **tidak** ikut ke Vercel — tambah manual di Project Settings, lalu redeploy. Tanpa env ini viewer tetap jalan, `/api/sync` balas 503. |
| `DISCORD_WEBHOOK_URL` | Opsional. Di Vercel notifikasi start tidak dikirim agar tidak spam saat instance serverless start/stop. |

Jangan set `PORT` di Vercel. Vercel atur `PORT` sendiri.

Catatan: di Vercel tidak ada file `.env`. Kode lewati baca `.env` saat env `VERCEL` ada, dan pakai env project.

## Deploy

Cara dashboard:

1. Push repo ke GitHub/GitLab/Bitbucket.
2. Buka vercel.com > Add New > Project, impor repo ini.
3. Framework preset: **Go** (otomatis dari `vercel.json`).
4. Tambah env di atas, lalu Deploy.

Cara CLI:

```bash
npm i -g vercel
vercel login
vercel link
vercel env add FIREBASE_SERVICE_ACCOUNT_JSON production
# tempel satu baris JSON service account
vercel env add FIREBASE_PROJECT_ID production
vercel --prod
```

Redeploy setelah ubah env: Deployments > Redeploy, atau push commit baru.

## Route

- `/` — dashboard desktop. Menu hamburger, grid penuh layar, gambar tampil sebagai gambar, `lat`/`lng` disembunyikan.
- `/mobile` — halaman HP. Hanya koleksi `reports`, tampil kartu.
- `/api/mobile/reports` — data HP. Hanya `reports`. Boleh `?limit=` maks 500.
- `/api/collections`, `/api/documents?collection=...` — data desktop.
- `/api/sync?collection=...&limit=...` — sync Firestore ke Neon skema `logger` (GET/POST, upsert per ID dokumen, skema/tabel dibuat otomatis). Tombol **Sync ke Neon** di `/` memanggilnya.
- `/healthz` — cek sehat, balas `{"ok":true}`.

## Tes lokal

```bash
go build -o app .
./app
curl http://localhost:8080/healthz
curl http://localhost:8080/mobile
curl "http://localhost:8080/api/mobile/reports?limit=2"
curl "http://localhost:8080/api/sync?collection=reports&limit=1"
```

Tes jalur Vercel (tanpa `.env`, tanpa Discord):

```bash
mkdir -p /tmp/fvtest && cp main.go go.mod go.sum /tmp/fvtest/
cd /tmp/fvtest && go build -o fv .
PORT=18099 VERCEL=1 FIREBASE_PROJECT_ID=testproj FIREBASE_SERVICE_ACCOUNT_JSON='{"type":"service_account","project_id":"testproj","private_key_id":"x","private_key":"-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7x\n-----END PRIVATE KEY-----\n","client_email":"a@testproj.iam.gserviceaccount.com","client_id":"1","auth_uri":"https://accounts.google.com/o/oauth2/auth","token_uri":"https://oauth2.googleapis.com/token"}' ./fv
curl http://localhost:18099/healthz
curl http://localhost:18099/mobile
```

Catatan: API Firestore butuh kredensial asli. Dengan kredensial palsu, `/healthz` dan `/mobile` tetap balas 200, tetapi `/api/mobile/reports` akan error dari Google. Itu normal untuk tes tanpa kredensial asli.

## Batas Vercel

- Fungsi serverless punya batas waktu dan memori. Atur batas waktu di dashboard Project Vercel jika perlu.
- Jangan commit `.env` atau file service account. `.gitignore` dan `.vercelignore` sudah cegah.
- Jika build gagal soal versi Go, pastikan `go 1.26.0` di `go.mod` didukung runtime Vercel saat deploy. Turunkan versi di `go.mod` hanya jika build error menyebut versi tidak didukung.
