package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/joho/godotenv"
	"google.golang.org/api/option"
	"google.golang.org/api/iterator"
)

type Config struct {
	ProjectID        string
	ServiceAccount   string // isi FIREBASE_SERVICE_ACCOUNT_JSON
	DiscordWebhook   string
	Port             string
	AppName          string
	DefaultLimit     int
}

func loadConfig() Config {
	if _, onVercel := os.LookupEnv("VERCEL"); !onVercel {
		_ = godotenv.Load() // lokal: pakai .env. Di Vercel: pakai env project, tanpa file .env.
	}

	cfg := Config{
		ProjectID:      firstNonEmpty(os.Getenv("FIREBASE_PROJECT_ID"), os.Getenv("VITE_FIREBASE_PROJECT_ID")),
		ServiceAccount: os.Getenv("FIREBASE_SERVICE_ACCOUNT_JSON"),
		DiscordWebhook: os.Getenv("DISCORD_WEBHOOK_URL"),
		Port:           os.Getenv("PORT"),
		AppName:          os.Getenv("APP_NAME"),
		DefaultLimit:   100,
	}
	if cfg.Port == "" {
		if _, onVercel := os.LookupEnv("VERCEL"); onVercel {
			cfg.Port = "3000"
		} else {
			cfg.Port = "8080"
		}
	}
	if cfg.AppName == "" {
		cfg.AppName = "Firestore Viewer (Go)"
	}
	// Jika FIREBASE_SERVICE_ACCOUNT_JSON kosong, coba baca dari file GOOGLE_APPLICATION_CREDENTIALS.
	if cfg.ServiceAccount == "" {
		if path := os.Getenv("GOOGLE_APPLICATION_CREDENTIALS"); path != "" {
			if b, err := os.ReadFile(path); err == nil {
				cfg.ServiceAccount = string(b)
			}
		}
	}
	// Project ID bisa diambil dari service account JSON.
	if cfg.ProjectID == "" && cfg.ServiceAccount != "" {
		var sa struct {
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal([]byte(cfg.ServiceAccount), &sa); err == nil {
			cfg.ProjectID = sa.ProjectID
		}
	}
	return cfg
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// kirimDiscord mengirim satu pesan ke Discord lewat webhook.
// Kegagalan hanya dicatat di log, aplikasi tetap jalan.
func kirimDiscord(ctx context.Context, cfg Config) {
	if cfg.DiscordWebhook == "" {
		log.Println("DISCORD_WEBHOOK_URL kosong, pesan Discord dilewati")
		return
	}
	hostname, _ := os.Hostname()
	waktu := time.Now().Format("2006-01-02 15:04:05 MST")
	payload := map[string]any{
		"username": "Firestore Viewer",
		"embeds": []map[string]any{{
			"title":       "🚀 Aplikasi dimulai",
			"description": fmt.Sprintf("**%s** baru saja mulai.\n\n• Project Firestore: `%s`\n• Waktu: %s\n• Host: `%s`\n• Port: `%s`", cfg.AppName, cfg.ProjectID, waktu, hostname, cfg.Port),
			"color":       5814783,
			"timestamp":   time.Now().UTC().Format(time.RFC3339),
		}},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.DiscordWebhook, bytes.NewReader(body))
	if err != nil {
		log.Printf("buat request Discord gagal: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("kirim ke Discord gagal: %v", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		log.Println("Pesan Discord terkirim")
	} else {
		log.Printf("Discord menolak pesan: status %s", resp.Status)
	}
}

type server struct {
	cfg         Config
	firestore   *firestore.Client
	tmpl        *template.Template
	tmplMobile  *template.Template
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ubah nilai Firestore (termasuk timestamp) jadi nilai yang aman untuk JSON.
func normalisasi(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalisasi(val)
		}
		return out
	case []any:
		for i := range x {
			x[i] = normalisasi(x[i])
		}
		return x
	case time.Time:
		return x.Format(time.RFC3339)
	default:
		return v
	}
}

func (s *server) handleCollections(w http.ResponseWriter, r *http.Request) {
	iter := s.firestore.Collections(r.Context())
	var names []string
	for {
		col, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		names = append(names, col.ID)
	}
	sort.Strings(names)
	writeJSON(w, http.StatusOK, map[string]any{"collections": names})
}

func (s *server) handleDocuments(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("collection")
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "query ?collection= wajib diisi"})
		return
	}
	limit := s.cfg.DefaultLimit
	// Boleh dibatasi lewat ?limit=, maksimal 500.
	var lim int
	if _, err := fmt.Sscanf(r.URL.Query().Get("limit"), "%d", &lim); err == nil && lim > 0 {
		limit = lim
	}
	if limit > 500 {
		limit = 500
	}
	iter := s.firestore.Collection(name).Limit(limit).Documents(r.Context())
	defer iter.Stop()
	docs := []map[string]any{}
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		docs = append(docs, map[string]any{"id": snap.Ref.ID, "data": normalisasi(snap.Data())})
	}
	writeJSON(w, http.StatusOK, map[string]any{"collection": name, "count": len(docs), "documents": docs})
}

func (s *server) handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	data := map[string]any{"AppName": s.cfg.AppName, "ProjectID": s.cfg.ProjectID}
	if err := s.tmpl.Execute(w, data); err != nil {
		log.Printf("render halaman gagal: %v", err)
	}
}

func (s *server) handleMobileHome(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	data := map[string]any{"AppName": s.cfg.AppName, "ProjectID": s.cfg.ProjectID}
	if err := s.tmplMobile.Execute(w, data); err != nil {
		log.Printf("render halaman mobile gagal: %v", err)
	}
}

// handleMobileReports hanya baca koleksi reports. Tidak terima nama koleksi lain.
func (s *server) handleMobileReports(w http.ResponseWriter, r *http.Request) {
	limit := s.cfg.DefaultLimit
	var lim int
	if _, err := fmt.Sscanf(r.URL.Query().Get("limit"), "%d", &lim); err == nil && lim > 0 {
		limit = lim
	}
	if limit > 500 {
		limit = 500
	}
	iter := s.firestore.Collection("reports").Limit(limit).Documents(r.Context())
	defer iter.Stop()
	docs := []map[string]any{}
	for {
		snap, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		docs = append(docs, map[string]any{"id": snap.Ref.ID, "data": normalisasi(snap.Data())})
	}
	writeJSON(w, http.StatusOK, map[string]any{"collection": "reports", "count": len(docs), "documents": docs})
}

const halamanHTML = `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.AppName}}</title>
<style>
*{box-sizing:border-box}html{color-scheme:light dark}
:root{--bg:#f6f7fb;--card:#fff;--text:#16192b;--muted:#6b7280;--line:#e7e9f2;--accent:#4f46e5;--accent2:#eef2ff;--soft:#f1f2f8;--radius:16px;--shadow:0 4px 20px rgba(20,22,45,.07)}
@media(prefers-color-scheme:dark){:root{--bg:#0e1018;--card:#171a26;--text:#e8eaf2;--muted:#9aa1b5;--line:#262b3d;--accent:#818cf8;--accent2:#232845;--soft:#1d2130;--shadow:0 4px 20px rgba(0,0,0,.35)}}
body{font-family:system-ui,-apple-system,'Segoe UI',Roboto,Arial,sans-serif;margin:0;padding:1.25rem 1rem 2rem;color:var(--text);background:radial-gradient(900px 420px at 15% -5%,rgba(99,102,241,.18),transparent 60%),radial-gradient(800px 400px at 90% -10%,rgba(56,189,248,.14),transparent 60%),var(--bg)}
main{width:100%;margin:0 auto}
h1{font-size:1.35rem;margin:0;letter-spacing:-.02em}.muted{color:var(--muted);font-size:.9rem;line-height:1.5}
.topbar{display:flex;align-items:center;gap:.75rem;background:var(--card);border:1px solid var(--line);border-radius:var(--radius);box-shadow:var(--shadow);padding:.8rem 1rem;position:sticky;top:.75rem;z-index:10;backdrop-filter:blur(8px)}
#btnMenu{display:inline-flex;align-items:center;gap:.45rem;width:auto!important;text-align:center;font-size:.9rem;font-weight:600;line-height:1;padding:.6rem .9rem;flex:0 0 auto;margin:0;border-radius:999px;background:var(--accent);color:#fff;border:0;transition:transform .15s,opacity .15s}#btnMenu:hover{opacity:.92;background:var(--accent)}#btnMenu:active{transform:scale(.97)}
.pill{display:inline-block;background:var(--accent2);color:var(--accent);border-radius:999px;padding:.15rem .6rem;font-size:.8rem;font-weight:700}
.sub{margin:.9rem .15rem .2rem}
#panelKiri{position:fixed;top:0;left:0;height:100dvh;width:min(300px,86vw);background:var(--card);color:var(--text);z-index:20;padding:1.15rem;box-shadow:8px 0 32px rgba(0,0,0,.22);transform:translateX(-105%);transition:transform .25s ease;overflow:auto;min-width:0;border-radius:0 20px 20px 0}#panelKiri.open{transform:none}
#panelKiri h3{margin:.1rem 0 .7rem;font-size:.95rem;letter-spacing:.02em}
#scrim{display:none}#scrim.show{display:block;position:fixed;inset:0;background:rgba(8,10,20,.45);z-index:15;backdrop-filter:blur(2px)}
.layout{display:grid;grid-template-columns:1fr;gap:1rem;margin-top:1rem}
#isi{background:var(--card);border:1px solid var(--line);border-radius:var(--radius);box-shadow:var(--shadow);padding:1.1rem 1.15rem;height:100dvh;max-height:calc(100dvh - 11.5rem);min-height:180px;display:flex;flex-direction:column;overflow:hidden}
#isi h2{margin:.1rem 0 .8rem;font-size:1.08rem;letter-spacing:-.01em}
button{display:block;width:100%;text-align:left;margin:.3rem 0;padding:.68rem .85rem;border:1px solid var(--line);border-radius:12px;background:var(--card);color:var(--text);cursor:pointer;font-size:.93rem;transition:background .15s,border-color .15s,transform .1s}
button:hover{background:var(--soft);border-color:var(--accent)}button:active{transform:scale(.99)}button.aktif{background:var(--accent2);border-color:var(--accent);color:var(--accent);font-weight:700}
.gridwrap{overflow:auto;border-radius:12px;flex:1 1 auto;min-height:0;width:100%}
.gridrow{display:grid;gap:.35rem 1rem;align-items:start}.gridrow>div{padding:.5rem .3rem;font-size:.9rem;overflow-wrap:anywhere;line-height:1.45}
.gridrow.head{background:var(--soft);border-radius:10px}.gridrow.head>div{font-weight:700;color:var(--muted);padding:.55rem .3rem;font-size:.8rem;text-transform:uppercase;letter-spacing:.05em}
.gridrow:not(.head){border-radius:10px}.gridrow:not(.head):hover{background:var(--soft)}
.gridrow img.sel{max-width:100%;max-height:180px;object-fit:contain;border-radius:12px;display:block;cursor:zoom-in;box-shadow:0 2px 10px rgba(0,0,0,.14);transition:transform .15s}.gridrow img.sel:hover{transform:scale(1.02)}
dialog{border:0;padding:0;max-width:95vw;max-height:90vh;border-radius:18px;background:transparent;box-shadow:0 18px 50px rgba(0,0,0,.45)}dialog img{max-width:95vw;max-height:90vh;display:block;border-radius:18px}dialog::backdrop{background:rgba(5,6,12,.72);backdrop-filter:blur(3px)}
@media(max-width:700px){body{padding:.75rem .6rem 1.5rem}.topbar{top:.5rem;padding:.65rem .75rem}#isi{padding:.9rem .8rem;max-height:calc(100dvh - 10.2rem)}}
</style></head><body>
<main>
<div class="topbar"><button id="btnMenu" aria-label="Menu">☰ Menu</button><h1>{{.AppName}}</h1><span class="pill">{{.ProjectID}}</span></div>
<p class="muted sub">Project Firestore: <b>{{.ProjectID}}</b> — pilih koleksi lewat menu, dokumen tampil di bawah. Data dibaca langsung dari Firestore.</p>
<div class="layout"><div id="panelKiri"><h3>Koleksi</h3><div id="koleksi">Memuat koleksi…</div></div><div id="isi"><p class="muted">Pilih koleksi untuk melihat dokumen.</p></div></div><div id="scrim"></div><dialog id="dlg"><img id="dlgimg" alt=""></dialog></main>
<script>
let aktif=null;
const panelKiri=document.getElementById('panelKiri');const scrim=document.getElementById('scrim');
function tutupMenu(){panelKiri.classList.remove('open');scrim.classList.remove('show')}
document.getElementById('btnMenu').addEventListener('click',()=>{panelKiri.classList.toggle('open');scrim.classList.toggle('show',panelKiri.classList.contains('open'))});
scrim.addEventListener('click',tutupMenu);
async function muatKoleksi(){
  const r=await fetch('/api/collections'); const j=await r.json();
  const box=document.getElementById('koleksi'); box.innerHTML='';
  if(j.error){box.textContent='Error: '+j.error;return}
  (j.collections||[]).forEach(n=>{
    const b=document.createElement('button'); b.textContent=n;
    b.onclick=()=>{aktif=n;document.querySelectorAll('#koleksi button').forEach(x=>x.classList.remove('aktif'));b.classList.add('aktif');muatDokumen(n);tutupMenu()};
    box.appendChild(b);
  });
  if(!(j.collections||[]).length) box.textContent='Tidak ada koleksi.';
}
async function muatDokumen(n){
  const isi=document.getElementById('isi'); isi.textContent='Memuat '+n+'…';
  const r=await fetch('/api/documents?collection='+encodeURIComponent(n));
  const j=await r.json();
  if(j.error){isi.textContent='Error: '+j.error;return}
  let html='<h2>'+n+' <span class="muted">('+j.count+' dokumen)</span></h2>';
  if(!j.documents.length){isi.innerHTML=html+'<p class="muted">Koleksi kosong.</p>';return}
  const kunci=[];
  j.documents.forEach(d=>{Object.keys(d.data||{}).forEach(k=>{const lk=k.toLowerCase();if(lk!=='id'&&lk!=='lat'&&lk!=='lng'&&!kunci.includes(k))kunci.push(k)})});
  if(!kunci.length){isi.innerHTML=html+'<p class="muted">Tidak ada kolom.</p>';return}
  const cols='grid-template-columns:repeat('+kunci.length+',minmax(140px,1fr))';
  html+='<div class="gridwrap"><div class="gridrow head" style="'+cols+'">';
  kunci.forEach(k=>{html+='<div>'+simp(k)+'</div>'});
  html+='</div>';
  j.documents.forEach(d=>{
    html+='<div class="gridrow" style="'+cols+'">';
    kunci.forEach(k=>{const v=d.data?d.data[k]:undefined;const g=gambar(v);html+='<div>'+(g?'<img class="sel" loading="lazy" src="'+simp(g)+'" alt="" onclick="bukaGambar(this.src)">':simp(v===undefined?'':(v!==null&&typeof v==='object'?JSON.stringify(v):String(v))))+'</div>'});
    html+='</div>';
  });
  isi.innerHTML=html+'</div>';
}
function gambar(v){
  if(typeof v!=='string')return null;
  const s=v.trim();
  if(/^data:image\/[a-z0-9.+-]+;base64,/i.test(s))return s;
  if(/^https?:\/\//i.test(s)&&/\.(png|jpe?g|gif|webp|svg|avif)(\?|#|$)/i.test(s))return s;
  return null;
}
function bukaGambar(src){const d=document.getElementById('dlg');document.getElementById('dlgimg').src=src;d.showModal()}
document.getElementById('dlg').addEventListener('click',e=>{if(e.target.id==='dlg')e.target.close()});
function simp(s){const d=document.createElement('div');d.textContent=s;return d.innerHTML}
muatKoleksi();
</script></body></html>`

const halamanMobileHTML = `<!doctype html>
<html lang="id"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Reports</title>
<style>*{box-sizing:border-box}body{margin:0;padding:.75rem .6rem 1.5rem;font-family:system-ui,-apple-system,'Segoe UI',Roboto,Arial,sans-serif;background:#f6f7fb;color:#16192b}main{max-width:560px;margin:0 auto}h1{font-size:1.25rem;margin:0}.muted{color:#6b7280;font-size:.9rem;line-height:1.5}.topbar{background:#fff;border:1px solid #e7e9f2;border-radius:16px;box-shadow:0 4px 20px rgba(20,22,45,.07);padding:.7rem .9rem;display:flex;gap:.6rem;align-items:center}.pill{background:#eef2ff;color:#4f46e5;border-radius:999px;padding:.15rem .6rem;font-size:.78rem;font-weight:700}.card{background:#fff;border:1px solid #e7e9f2;border-radius:16px;box-shadow:0 4px 20px rgba(20,22,45,.07);padding:.95rem 1rem;margin-top:.75rem}.card h2{margin:.1rem 0 .55rem;font-size:1rem}.field{display:grid;grid-template-columns:105px 1fr;gap:.35rem .7rem;padding:.28rem 0;font-size:.9rem}.field .k{color:#6b7280;font-weight:600;overflow-wrap:anywhere}.field .v{overflow-wrap:anywhere}.card img.foto{width:100%;max-height:240px;object-fit:contain;border-radius:12px;display:block;cursor:zoom-in;background:#f1f2f8}dialog{border:0;padding:0;max-width:95vw;max-height:90vh;border-radius:18px;background:transparent}dialog img{max-width:95vw;max-height:90vh;display:block;border-radius:18px}dialog::backdrop{background:rgba(5,6,12,.72)}button{border:0;border-radius:999px;background:#4f46e5;color:#fff;font-weight:600;padding:.55rem 1rem;cursor:pointer}@media(prefers-color-scheme:dark){body{background:#0e1018;color:#e8eaf2}.topbar,.card{background:#171a26;border-color:#262b3d}.muted,.field .k{color:#9aa1b5}.pill{background:#232845;color:#818cf8}}</style>
</head><body><main>
<div class="topbar"><h1>Reports</h1><span class="pill">{{.ProjectID}}</span></div>
<p class="muted">Hanya koleksi <b>reports</b>. <button id="muatLagi" type="button">Muat ulang</button></p>
<div id="isi"><p class="muted">Memuat reports…</p></div>
<dialog id="dlg"><img id="dlgimg" alt=""></dialog>
<script>
function simp(s){const d=document.createElement('div');d.textContent=s;return d.innerHTML}
function gambar(v){if(typeof v!=='string')return null;const s=v.trim();if(/^data:image\/[a-z0-9.+-]+;base64,/i.test(s))return s;if(/^https?:\/\//i.test(s)&&/\.(png|jpe?g|gif|webp|svg|avif)(\?|#|$)/i.test(s))return s;return null}
function bukaGambar(src){document.getElementById('dlgimg').src=src;document.getElementById('dlg').showModal()}
document.getElementById('dlg').addEventListener('click',e=>{if(e.target.id==='dlg')e.target.close()});
document.getElementById('muatLagi').addEventListener('click',muatReports);
async function muatReports(){const isi=document.getElementById('isi');isi.innerHTML='<p class="muted">Memuat reports…</p>';const r=await fetch('/api/mobile/reports');const j=await r.json();if(j.error){isi.innerHTML='<div class="card"><p class="muted">Error: '+simp(j.error)+'</p></div>';return}if(!j.documents.length){isi.innerHTML='<div class="card"><p class="muted">Koleksi reports kosong.</p></div>';return}let html='<p class="muted">'+j.count+' laporan</p>';j.documents.forEach(d=>{html+='<div class="card"><h2>'+simp(d.data&&d.data.note?String(d.data.note):'Laporan')+'</h2>';Object.keys(d.data||{}).forEach(k=>{const lk=k.toLowerCase();if(lk==='id'||lk==='lat'||lk==='lng')return;const v=d.data[k];const g=gambar(v);if(g){html+='<div class="field"><div class="k">'+simp(k)+'</div><div class="v"><img class="foto" loading="lazy" src="'+simp(g)+'" onclick="bukaGambar(this.src)"></div></div>'}else{html+='<div class="field"><div class="k">'+simp(k)+'</div><div class="v">'+simp(v===null||v===undefined?'':(typeof v==='object'?JSON.stringify(v):String(v)))+'</div></div>'}});html+='</div>'});isi.innerHTML=html}
muatReports();
</script></body></html>`

func main() {
	cfg := loadConfig()
	if cfg.ServiceAccount == "" && os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") == "" {
		log.Fatal("FIREBASE_SERVICE_ACCOUNT_JSON kosong. Isi di .env lokal atau di Vercel Project Settings > Environment Variables (lihat .env.example).")
	}
	if cfg.ProjectID == "" {
		log.Fatal("Project ID kosong. Isi FIREBASE_PROJECT_ID di .env atau di Vercel Environment Variables.")
	}

	ctx := context.Background()
	var opts []option.ClientOption
	if cfg.ServiceAccount != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(cfg.ServiceAccount)))
	}
	client, err := firestore.NewClient(ctx, cfg.ProjectID, opts...)
	if err != nil {
		log.Fatalf("hubungkan Firestore gagal: %v", err)
	}
	defer client.Close()

	if _, onVercel := os.LookupEnv("VERCEL"); !onVercel {
		// Setiap aplikasi mulai lokal -> kirim pesan ke Discord.
		// Di Vercel serverless, instance sering start/stop, jadi notifikasi dilewati.
		kirimDiscord(ctx, cfg)
	}

	tmpl, err := template.New("home").Parse(halamanHTML)
	if err != nil {
		log.Fatalf("parse template gagal: %v", err)
	}
	tmplMobile, err := template.New("mobile").Parse(halamanMobileHTML)
	if err != nil {
		log.Fatalf("parse template mobile gagal: %v", err)
	}
	s := &server{cfg: cfg, firestore: client, tmpl: tmpl, tmplMobile: tmplMobile}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleHome)
	mux.HandleFunc("/mobile", s.handleMobileHome)
	mux.HandleFunc("/api/mobile/reports", s.handleMobileReports)
	mux.HandleFunc("/api/collections", s.handleCollections)
	mux.HandleFunc("/api/documents", s.handleDocuments)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, map[string]any{"ok": true}) })

	addr := ":" + cfg.Port
	log.Printf("%s jalan di http://localhost%s (project: %s)", cfg.AppName, addr, cfg.ProjectID)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server berhenti: %v", err)
	}
}
