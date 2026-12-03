package apiapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zvenians/asset-wbl/backend/internal/worker"
	"golang.org/x/crypto/bcrypt"
)

type app struct{ db *pgxpool.Pool }
type identity struct{ ID, Role string }
type keyType int

var loginAttempts = struct {
	sync.Mutex
	lastPruned time.Time
	entries    map[string]struct {
		count int
		until time.Time
	}
}{entries: make(map[string]struct {
	count int
	until time.Time
})}

const identityKey keyType = 1

func respond(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, code int, msg string) {
	respond(w, code, map[string]string{"error": msg})
}
func (a app) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || t == "" {
			fail(w, 401, "Login diperlukan")
			return
		}
		h := sha256.Sum256([]byte(t))
		var id identity
		err := a.db.QueryRow(r.Context(), "SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now() AND u.active", hex.EncodeToString(h[:])).Scan(&id.ID, &id.Role)
		if errors.Is(err, pgx.ErrNoRows) {
			fail(w, 401, "Sesi tidak valid")
			return
		}
		if err != nil {
			fail(w, 503, "Layanan sedang tidak tersedia. Coba lagi.")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identityKey, id)))
	})
}
func who(r *http.Request) identity { return r.Context().Value(identityKey).(identity) }
func staff(w http.ResponseWriter, r *http.Request) bool {
	if who(r).Role == "reporter" {
		fail(w, 403, "Akses ditolak")
		return false
	}
	return true
}
func (a app) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var q struct{ Email, Password, Portal string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil ||
		len(q.Email) > 254 || len(q.Password) > 72 || strings.TrimSpace(q.Email) == "" || q.Password == "" {
		fail(w, 400, "Isi email dan kata sandi dengan benar.")
		return
	}
	if q.Portal != "" && q.Portal != "reporting" && q.Portal != "workspace" {
		fail(w, 400, "Halaman masuk tidak dikenal.")
		return
	}
	host, _, splitErr := net.SplitHostPort(r.RemoteAddr)
	if splitErr != nil {
		host = r.RemoteAddr
	}
	now := time.Now()
	loginAttempts.Lock()
	if now.Sub(loginAttempts.lastPruned) >= time.Minute {
		for key, entry := range loginAttempts.entries {
			if !now.Before(entry.until) {
				delete(loginAttempts.entries, key)
			}
		}
		loginAttempts.lastPruned = now
	}
	record := loginAttempts.entries[host]
	if !now.Before(record.until) {
		record.count = 0
		record.until = now.Add(time.Minute)
	}
	if record.count >= 10 {
		loginAttempts.Unlock()
		w.Header().Set("Retry-After", strconv.Itoa(int(time.Until(record.until).Seconds())+1))
		fail(w, 429, "Terlalu banyak percobaan masuk. Coba lagi sebentar.")
		return
	}
	record.count++
	loginAttempts.entries[host] = record
	loginAttempts.Unlock()
	var id, role, hash string
	err := a.db.QueryRow(r.Context(), "SELECT id,role,password_hash FROM users WHERE email=$1 AND active", strings.ToLower(strings.TrimSpace(q.Email))).Scan(&id, &role, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		fail(w, 503, "Layanan masuk sedang tidak tersedia. Coba lagi.")
		return
	}
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(q.Password)) != nil {
		fail(w, 401, "Email atau kata sandi salah")
		return
	}
	if q.Portal == "reporting" && role != "reporter" {
		fail(w, 403, "Gunakan akun pelapor untuk masuk ke portal ini.")
		return
	}
	if q.Portal == "workspace" && role == "reporter" {
		fail(w, 403, "Masuk lewat Portal Pelaporan jika Anda memakai akun pelapor.")
		return
	}
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		fail(w, 500, "Gagal membuat sesi")
		return
	}
	token := hex.EncodeToString(b)
	h := sha256.Sum256([]byte(token))
	// Verify the identity again under a row lock after the expensive password comparison.
	// A concurrent reset or deactivation must either invalidate or precede this session.
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		fail(w, 503, "Layanan masuk sedang tidak tersedia")
		return
	}
	defer tx.Rollback(r.Context())
	var current string
	err = tx.QueryRow(r.Context(), `SELECT role FROM users WHERE id=$1 AND active AND password_hash=$2 FOR SHARE`, id, hash).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) || current != role {
		fail(w, 401, "Akun berubah. Silakan masuk lagi.")
		return
	}
	if err != nil {
		fail(w, 503, "Layanan masuk sedang tidak tersedia")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '12 hours')`, hex.EncodeToString(h[:]), id)
	if err != nil || tx.Commit(r.Context()) != nil {
		fail(w, 503, "Sesi belum tersimpan")
		return
	}
	respond(w, 200, map[string]string{"token": token, "role": role})
}
func (a app) me(w http.ResponseWriter, r *http.Request) { id := who(r); respond(w, 200, id) }

func (a app) assets(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	switch r.Method {
	case "GET":
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		if page > 100000 {
			page = 100000
		}
		q := r.URL.Query().Get("q")
		kind := r.URL.Query().Get("kind")
		locationID := r.URL.Query().Get("location_id")
		unit := r.URL.Query().Get("unit")
		if locationID != "" {
			valid, _ := regexp.MatchString(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`, locationID)
			if !valid {
				fail(w, 422, "Lokasi tidak valid")
				return
			}
		}
		if kind != "vehicle" && kind != "property" && kind != "" {
			fail(w, 422, "Jenis aset tidak valid")
			return
		}
		filter := " FROM assets a JOIN categories c ON c.id=a.category_id JOIN business_units b ON b.id=a.unit_id LEFT JOIN locations l ON l.id=a.location_id LEFT JOIN locations parent ON parent.id=l.parent_id WHERE a.archived_at IS NULL AND ($1='' OR a.inventory_no ILIKE '%'||$1||'%' OR a.name ILIKE '%'||$1||'%') AND ($2='' OR ($2='property' AND c.kind IN ('land','building')) OR c.kind=$2) AND ($3='' OR a.location_id IN (WITH RECURSIVE tree(id) AS (SELECT nullif($3,'')::uuid UNION SELECT child.id FROM locations child JOIN tree ON child.parent_id=tree.id) SELECT id FROM tree)) AND ($4='' OR b.name=$4)"
		var total int
		if err := a.db.QueryRow(r.Context(), "SELECT count(*)"+filter, q, kind, locationID, unit).Scan(&total); err != nil {
			fail(w, 500, "Gagal menghitung aset")
			return
		}
		order := "a.created_at DESC"
		if requested := r.URL.Query().Get("sort"); requested != "" {
			fields := map[string]string{"name": "a.name", "category": "c.name", "unit": "b.name", "location": "coalesce(parent.name,l.name)", "condition": "a.condition", "usage_status": "a.usage_status", "custodian": "a.custodian"}
			if who(r).Role == "admin" {
				fields["purchase_cost"] = "a.purchase_cost"
			}
			key := strings.TrimPrefix(requested, "-")
			column, ok := fields[key]
			if !ok {
				fail(w, 422, "Kolom pengurutan tidak tersedia")
				return
			}
			order = column + " ASC"
			if key != requested {
				order = column + " DESC"
			}
		}
		rows, err := a.db.Query(r.Context(), "SELECT a.id,a.inventory_no,a.name,c.name,c.kind,b.name,a.condition,a.usage_status,coalesce(parent.name,l.name),CASE WHEN parent.id IS NOT NULL THEN l.name END,a.location_detail,a.custodian,CASE WHEN $6='admin' THEN a.purchase_cost::text END"+filter+" ORDER BY "+order+" NULLS LAST,a.id LIMIT 25 OFFSET $5", q, kind, locationID, unit, (page-1)*25, who(r).Role)
		if err != nil {
			fail(w, 500, "Gagal memuat aset")
			return
		}
		defer rows.Close()
		items := []any{}
		for rows.Next() {
			var id, no, name, category, kind, unit, condition, status string
			var building, area, cost *string
			var locationDetail, custodian string
			if rows.Scan(&id, &no, &name, &category, &kind, &unit, &condition, &status, &building, &area, &locationDetail, &custodian, &cost) == nil {
				items = append(items, map[string]any{"id": id, "inventory_no": no, "name": name, "category": category, "kind": kind, "unit": unit, "condition": condition, "usage_status": status,
					"building": building, "area": area, "location_detail": locationDetail, "custodian": custodian, "purchase_cost": cost})
			}
		}
		respond(w, 200, map[string]any{"items": items, "page": page, "total": total, "page_size": 25})
	case "POST":
		a.createAsset(w, r)
	default:
		w.WriteHeader(405)
	}
}
func (a app) asset(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	id := chi.URLParam(r, "id")
	switch r.Method {
	case "GET":
		a.assetRecord(w, r, id)
	case "DELETE":
		fail(w, 409, "Gunakan alur disposal untuk mengeluarkan aset dari daftar aktif")
	default:
		w.WriteHeader(405)
	}
}
func (a app) master(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	kind := chi.URLParam(r, "kind")
	var sql string
	switch kind {
	case "categories":
		sql = "SELECT id,name,kind FROM categories ORDER BY name"
	case "units":
		sql = "SELECT id,name,'' FROM business_units ORDER BY name"
	case "departments":
		sql = "SELECT d.id,d.name || coalesce(' · ' || u.name,''),'' FROM departments d LEFT JOIN business_units u ON u.id=d.unit_id ORDER BY d.name,u.name"
	case "conditions":
		sql = "SELECT DISTINCT condition,replace(condition,'_',' '),'' FROM assets ORDER BY 1"
	case "usage-status":
		sql = "SELECT DISTINCT usage_status,replace(usage_status,'_',' '),'' FROM assets ORDER BY 1"
	case "locations":
		sql = "SELECT id,name,'' FROM locations ORDER BY name"
	default:
		fail(w, 404, "Master tidak ditemukan")
		return
	}
	rows, err := a.db.Query(r.Context(), sql)
	if err != nil {
		fail(w, 500, "Gagal memuat master")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var id, name, extra string
		if rows.Scan(&id, &name, &extra) == nil {
			items = append(items, map[string]string{"id": id, "name": name, "kind": extra})
		}
	}
	respond(w, 200, items)
}
func (a app) reports(w http.ResponseWriter, r *http.Request) {
	id := who(r)
	rows, err := a.db.Query(r.Context(), "SELECT id,asset_id,description,location_text,urgency,status,created_at,incident_type,EXISTS(SELECT 1 FROM report_photos p WHERE p.report_id=r.id) FROM damage_reports r WHERE $1<>'reporter' OR reporter_id=$2 ORDER BY created_at DESC LIMIT 100", id.Role, id.ID)
	if err != nil {
		fail(w, 500, "Gagal memuat laporan")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var reportID, description, location, urgency, status, incidentType string
		var assetID *string
		var created time.Time
		var hasPhoto bool
		if rows.Scan(&reportID, &assetID, &description, &location, &urgency, &status, &created, &incidentType, &hasPhoto) == nil {
			items = append(items, map[string]any{"id": reportID, "asset_id": assetID, "description": description, "location": location, "urgency": urgency, "status": status, "created_at": created, "has_photo": hasPhoto, "incident_type": incidentType})
		}
	}
	respond(w, 200, items)
}
func (a app) createReport(w http.ResponseWriter, r *http.Request) {
	var q struct {
		IncidentType string  `json:"incident_type"`
		AssetID      *string `json:"asset_id"`
		Location     string  `json:"location"`
		Description  string  `json:"description"`
		Urgency      string  `json:"urgency"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&q) != nil {
		fail(w, 422, "Input laporan tidak valid")
		return
	}
	// Older clients used the damage-only reporting form.
	if q.IncidentType == "" {
		q.IncidentType = "damage"
	}
	if q.IncidentType != "damage" && q.IncidentType != "loss" && q.IncidentType != "other" {
		fail(w, 422, "Jenis insiden tidak valid")
		return
	}
	q.Description = strings.TrimSpace(q.Description)
	q.Location = strings.TrimSpace(q.Location)
	if utf8.RuneCountInString(q.Description) < 10 || q.Location == "" {
		fail(w, 422, "Lokasi dan uraian minimal 10 karakter wajib diisi")
		return
	}
	if q.Urgency != "rendah" && q.Urgency != "sedang" && q.Urgency != "tinggi" {
		fail(w, 422, "Urgensi tidak valid")
		return
	}
	var id string
	err := a.db.QueryRow(r.Context(), "INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency,incident_type) VALUES($1,$2,$3,$4,$5,$6) RETURNING id", who(r).ID, q.AssetID, q.Location, q.Description, q.Urgency, q.IncidentType).Scan(&id)
	if err != nil {
		fail(w, 422, "Laporan gagal disimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id, "status": "baru"})
}

// NewHandler constructs the HTTP API used by both the local server and Vercel.
// The caller owns the database pool lifecycle.
func NewHandler(db *pgxpool.Pool) http.Handler {
	a := app{db}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, middleware.RequestID)
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			origin := req.Header.Get("Origin")
			if origin != "" && slices.ContainsFunc(strings.Split(os.Getenv("WEB_ORIGIN"), ","), func(allowed string) bool { return strings.TrimSpace(allowed) == origin }) {
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
			if req.Method == "OPTIONS" {
				w.WriteHeader(204)
				return
			}
			next.ServeHTTP(w, req)
		})
	})
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var ready bool
		if err := db.QueryRow(ctx, `SELECT to_regclass('users') IS NOT NULL AND to_regclass('asset_revaluations') IS NOT NULL`).Scan(&ready); err != nil || !ready {
			fail(w, 503, "Database tidak tersedia")
			return
		}
		respond(w, 200, map[string]string{"status": "ok"})
	})
	r.Get("/api/internal/worker", func(w http.ResponseWriter, r *http.Request) {
		secret := os.Getenv("CRON_SECRET")
		if secret == "" || r.Header.Get("Authorization") != "Bearer "+secret {
			fail(w, http.StatusUnauthorized, "Akses ditolak")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		if err := worker.Run(ctx, db); err != nil {
			fail(w, http.StatusServiceUnavailable, "Worker gagal dijalankan")
			return
		}
		if err := worker.SendPending(ctx, db); err != nil {
			fail(w, http.StatusServiceUnavailable, "Pengiriman email gagal")
			return
		}
		respond(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	r.Post("/api/v1/auth/login", a.login)
	r.Group(func(r chi.Router) {
		r.Use(a.auth)
		r.Get("/api/v1/auth/me", a.me)
		r.Post("/api/v1/auth/logout", a.logout)
		r.Get("/api/v1/dashboard", a.dashboard)
		r.Get("/api/v1/dashboard/activity", a.assetActivity)
		r.MethodFunc("GET", "/api/v1/assets", a.assets)
		r.MethodFunc("POST", "/api/v1/assets", a.assets)
		r.MethodFunc("GET", "/api/v1/assets/{id}", a.asset)
		r.MethodFunc("DELETE", "/api/v1/assets/{id}", a.asset)
		r.Get("/api/v1/master/{kind}", a.master)
		r.Get("/api/v1/reports", a.reports)
		r.Post("/api/v1/reports", a.createReport)
		registerOperations(r, a)
	})
	if dir := os.Getenv("WEB_DIST_DIR"); dir != "" {
		if _, err := fs.Stat(os.DirFS(dir), "index.html"); err != nil {
			log.Fatalf("WEB_DIST_DIR: %v", err)
		}
		r.Handle("/*", http.FileServer(http.Dir(dir)))
		r.Get("/assets/{id}",func(w http.ResponseWriter,r *http.Request){if !disposalUUID.MatchString(chi.URLParam(r,"id")){http.FileServer(http.Dir(dir)).ServeHTTP(w,r);return};http.ServeFile(w,r,dir+"/index.html")})
		r.Get("/assets/{id}/edit",func(w http.ResponseWriter,r *http.Request){http.ServeFile(w,r,dir+"/index.html")})
	}
	if dir := os.Getenv("PORTAL_DIST_DIR"); dir != "" {
		if _, err := fs.Stat(os.DirFS(dir), "index.html"); err != nil {
			log.Fatalf("PORTAL_DIST_DIR: %v", err)
		}
		r.Get("/pelaporan", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/pelaporan/", http.StatusTemporaryRedirect)
		})
		r.Handle("/pelaporan/*", http.StripPrefix("/pelaporan", http.FileServer(http.Dir(dir))))
	}
	return r
}
