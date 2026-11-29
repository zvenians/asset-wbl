package main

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
	"os/signal"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
		err := a.db.QueryRow(r.Context(), "SELECT u.id,u.role FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()", hex.EncodeToString(h[:])).Scan(&id.ID, &id.Role)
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
	err := a.db.QueryRow(r.Context(), "SELECT id,role,password_hash FROM users WHERE email=$1", strings.ToLower(strings.TrimSpace(q.Email))).Scan(&id, &role, &hash)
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
	_, err = a.db.Exec(r.Context(), "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '12 hours')", hex.EncodeToString(h[:]), id)
	if err != nil {
		fail(w, 500, "Gagal menyimpan sesi")
		return
	}
	respond(w, 200, map[string]string{"token": token, "role": role})
}
func (a app) me(w http.ResponseWriter, r *http.Request) { id := who(r); respond(w, 200, id) }
func (a app) dashboard(w http.ResponseWriter, r *http.Request) {
	if !staff(w, r) {
		return
	}
	var total, vehicles, openWO, openReports, duePlans, dueVehicles, dueDocuments int
	var cost string
	err := a.db.QueryRow(r.Context(), "SELECT count(*),count(*) FILTER(WHERE c.kind='vehicle'),coalesce(sum(a.purchase_cost),0)::text FROM assets a JOIN categories c ON c.id=a.category_id WHERE a.archived_at IS NULL").Scan(&total, &vehicles, &cost)
	if err != nil {
		fail(w, 500, "Gagal memuat ringkasan")
		return
	}
	err = a.db.QueryRow(r.Context(), `
	 SELECT
	  (SELECT count(*) FROM work_orders WHERE status NOT IN ('selesai','ditolak')),
	  (SELECT count(*) FROM damage_reports WHERE status='baru'),
	  (SELECT count(*) FROM maintenance_plans p JOIN assets a ON a.id=p.asset_id
	   WHERE p.active AND a.archived_at IS NULL AND p.next_due <= (now() AT TIME ZONE 'Asia/Makassar')::date+30),
	  (SELECT count(*) FROM vehicles v JOIN assets a ON a.id=v.asset_id
	   WHERE a.archived_at IS NULL AND least(v.annual_due,v.five_year_due) <= (now() AT TIME ZONE 'Asia/Makassar')::date+30),
	  (SELECT count(*) FROM documents WHERE (sensitivity='internal' OR $1='admin')
	   AND expires_on <= (now() AT TIME ZONE 'Asia/Makassar')::date+30)`, who(r).Role).
		Scan(&openWO, &openReports, &duePlans, &dueVehicles, &dueDocuments)
	if err != nil {
		fail(w, 503, "Ringkasan pekerjaan belum bisa dimuat.")
		return
	}
	readGroups := func(sql string) []map[string]any {
		rows, e := a.db.Query(r.Context(), sql)
		if e != nil {
			return []map[string]any{}
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var name string
			var count int
			if rows.Scan(&name, &count) == nil {
				out = append(out, map[string]any{"name": name, "count": count})
			}
		}
		return out
	}
	kinds := readGroups("SELECT c.kind,count(*) FROM assets a JOIN categories c ON c.id=a.category_id WHERE a.archived_at IS NULL GROUP BY c.kind ORDER BY count(*) DESC")
	units := readGroups("SELECT b.name,count(*) FROM assets a JOIN business_units b ON b.id=a.unit_id WHERE a.archived_at IS NULL GROUP BY b.name ORDER BY count(*) DESC LIMIT 8")
	conditions := readGroups("SELECT condition,count(*) FROM assets WHERE archived_at IS NULL GROUP BY condition ORDER BY count(*) DESC")
	activity := []map[string]any{}
	rows, e := a.db.Query(r.Context(), "SELECT action,entity_type,created_at FROM audit_log ORDER BY created_at DESC LIMIT 6")
	if e == nil {
		for rows.Next() {
			var action, entity string
			var at time.Time
			if rows.Scan(&action, &entity, &at) == nil {
				activity = append(activity, map[string]any{"action": action, "entity": entity, "at": at})
			}
		}
		rows.Close()
	}
	result := map[string]any{"total_assets": total, "vehicles": vehicles, "open_work_orders": openWO, "open_reports": openReports, "due_plans": duePlans, "due_vehicles": dueVehicles, "due_documents": dueDocuments, "kinds": kinds, "units": units, "conditions": conditions, "activity": activity, "simulation": true}
	if who(r).Role == "admin" {
		result["purchase_cost"] = cost
	}
	respond(w, 200, result)
}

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
		filter := " FROM assets a JOIN categories c ON c.id=a.category_id JOIN business_units b ON b.id=a.unit_id LEFT JOIN locations l ON l.id=a.location_id LEFT JOIN locations parent ON parent.id=l.parent_id WHERE a.archived_at IS NULL AND ($1='' OR a.inventory_no ILIKE '%'||$1||'%' OR a.name ILIKE '%'||$1||'%') AND ($2='' OR ($2='property' AND c.kind IN ('land','building')) OR c.kind=$2) AND ($3='' OR a.location_id=nullif($3,'')::uuid) AND ($4='' OR b.name=$4)"
		var total int
		if err := a.db.QueryRow(r.Context(), "SELECT count(*)"+filter, q, kind, locationID, unit).Scan(&total); err != nil {
			fail(w, 500, "Gagal menghitung aset")
			return
		}
		rows, err := a.db.Query(r.Context(), "SELECT a.id,a.inventory_no,a.name,c.name,c.kind,b.name,a.condition,a.usage_status,coalesce(parent.name,l.name),CASE WHEN parent.id IS NOT NULL THEN l.name END,a.location_detail,a.custodian,CASE WHEN $6='admin' THEN a.purchase_cost::text END"+filter+" ORDER BY a.created_at DESC,a.id LIMIT 25 OFFSET $5", q, kind, locationID, unit, (page-1)*25, who(r).Role)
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
		tx, err := a.db.Begin(r.Context())
		if err != nil {
			fail(w, 500, "Transaksi gagal")
			return
		}
		defer tx.Rollback(r.Context())
		tag, err := tx.Exec(r.Context(), "UPDATE assets SET archived_at=now(),updated_at=now() WHERE id=$1 AND archived_at IS NULL", id)
		if err != nil || tag.RowsAffected() == 0 {
			fail(w, 404, "Aset tidak ditemukan")
			return
		}
		if _, err = tx.Exec(r.Context(), "INSERT INTO audit_log(actor_id,action,entity_type,entity_id) VALUES($1,'archive','asset',$2)", who(r).ID, id); err != nil {
			fail(w, 500, "Audit gagal")
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			fail(w, 500, "Transaksi gagal")
			return
		}
		respond(w, 200, map[string]string{"status": "archived"})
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
	rows, err := a.db.Query(r.Context(), "SELECT id,asset_id,description,location_text,urgency,status,created_at,EXISTS(SELECT 1 FROM report_photos p WHERE p.report_id=r.id) FROM damage_reports r WHERE $1<>'reporter' OR reporter_id=$2 ORDER BY created_at DESC LIMIT 100", id.Role, id.ID)
	if err != nil {
		fail(w, 500, "Gagal memuat laporan")
		return
	}
	defer rows.Close()
	items := []any{}
	for rows.Next() {
		var reportID, description, location, urgency, status string
		var assetID *string
		var created time.Time
		var hasPhoto bool
		if rows.Scan(&reportID, &assetID, &description, &location, &urgency, &status, &created, &hasPhoto) == nil {
			items = append(items, map[string]any{"id": reportID, "asset_id": assetID, "description": description, "location": location, "urgency": urgency, "status": status, "created_at": created, "has_photo": hasPhoto})
		}
	}
	respond(w, 200, items)
}
func (a app) createReport(w http.ResponseWriter, r *http.Request) {
	var q struct {
		AssetID     *string `json:"asset_id"`
		Location    string  `json:"location"`
		Description string  `json:"description"`
		Urgency     string  `json:"urgency"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&q) != nil {
		fail(w, 422, "Input laporan tidak valid")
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
	err := a.db.QueryRow(r.Context(), "INSERT INTO damage_reports(reporter_id,asset_id,location_text,description,urgency) VALUES($1,$2,$3,$4,$5) RETURNING id", who(r).ID, q.AssetID, q.Location, q.Description, q.Urgency).Scan(&id)
	if err != nil {
		fail(w, 422, "Laporan gagal disimpan")
		return
	}
	respond(w, 201, map[string]string{"id": id, "status": "baru"})
}
func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL required")
	}
	db, err := pgxpool.New(context.Background(), url)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	startup, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	err = db.Ping(startup)
	cancelStartup()
	if err != nil {
		log.Fatal(err)
	}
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
	r.Post("/api/v1/auth/login", a.login)
	r.Group(func(r chi.Router) {
		r.Use(a.auth)
		r.Get("/api/v1/auth/me", a.me)
		r.Post("/api/v1/auth/logout", a.logout)
		r.Get("/api/v1/dashboard", a.dashboard)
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
	addr := os.Getenv("API_ADDR")
	if addr == "" && os.Getenv("PORT") != "" {
		addr = ":" + os.Getenv("PORT")
	}
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("API listening %s", addr)
	server := &http.Server{Addr: addr, Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 65 * time.Second, IdleTimeout: 60 * time.Second}
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-stop.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-done
}
