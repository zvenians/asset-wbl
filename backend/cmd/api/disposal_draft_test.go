package apiapp

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPrivateDraftAndEvidence(t *testing.T) {
	dsn := os.Getenv("DISPOSAL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable demo database")
	}
	t.Setenv("FILE_STORAGE_DIR", t.TempDir())
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var asset string
	err = db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id) SELECT gen_random_uuid()::text,'Uji draf',category_id,unit_id FROM assets LIMIT 1 RETURNING id`).Scan(&asset)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(db)
	call := func(method, path, token, kind string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", kind)
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, req)
		return out
	}
	check := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("got %d want %d: %s", w.Code, status, w.Body.String())
		}
	}
	login := func(email, password string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"email": email, "password": password})
		response := call("POST", "/api/v1/auth/login", "", "application/json", body)
		check(response, 200)
		var session struct{ Token string }
		if err := json.Unmarshal(response.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		return session.Token
	}
	staff := login("staff@demo.wbl.test", "DemoStaff!2026")
	admin := login("admin@demo.wbl.test", "DemoAdmin!2026")
	post := func(method, path, token string, data any) *httptest.ResponseRecorder {
		body, _ := json.Marshal(data)
		return call(method, path, token, "application/json", body)
	}
	draft := map[string]any{"draft": true, "asset_id": asset, "reason": "lainnya", "explanation": ""}
	responses := make(chan *httptest.ResponseRecorder, 2)
	var group sync.WaitGroup
	for range 2 {
		group.Add(1)
		go func() { defer group.Done(); responses <- post("POST", "/api/v1/disposals", staff, draft) }()
	}
	group.Wait()
	close(responses)
	var id string
	conflicts := 0
	for response := range responses {
		switch response.Code {
		case 409:
			conflicts++
		case 201:
			var result struct{ ID string }
			if err = json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			id = result.ID
		default:
			t.Fatal(response.Code, response.Body.String())
		}
	}
	if id == "" || conflicts != 1 {
		t.Fatalf("id %s conflicts %d", id, conflicts)
	}
	path := "/api/v1/disposals/" + id
	check(call("GET", path, admin, "", nil), 404)
	check(post("PUT", path+"/draft", admin, draft), 404)
	draft["explanation"] = "Sedang dilengkapi"
	check(post("PUT", path+"/draft", staff, draft), 200)
	draft["draft"] = false
	check(post("PUT", path+"/draft", staff, draft), 422)
	img := image.NewRGBA(image.Rect(0, 0, 320, 100))
	img.Set(0, 0, color.White)
	var picture bytes.Buffer
	if err = png.Encode(&picture, img); err != nil {
		t.Fatal(err)
	}
	upload := func(target, token, filename string, data []byte, metadata string) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		file, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write(data); err != nil {
			t.Fatal(err)
		}
		if metadata != "" {
			if err = writer.WriteField("metadata", metadata); err != nil {
				t.Fatal(err)
			}
		}
		if err = writer.Close(); err != nil {
			t.Fatal(err)
		}
		return call("POST", target, token, writer.FormDataContentType(), body.Bytes())
	}
	check(upload(path+"/photos", admin, "one.png", picture.Bytes(), ""), 403)
	check(upload(path+"/photos", staff, "one.pdf", picture.Bytes(), ""), 422)
	check(upload(path+"/photos", staff, "one.png", picture.Bytes()[:36], ""), 422)
	t.Run("hosting limit", func(t *testing.T) {
		t.Setenv("VERCEL", "1")
		response := call("GET", "/api/v1/storage/limits", staff, "", nil)
		check(response, 200)
		var limits map[string]int
		if err := json.Unmarshal(response.Body.Bytes(), &limits); err != nil || limits["photo"] != 4<<20 {
			t.Fatal("hosting limit", limits, err)
		}
		check(upload(path+"/photos", staff, "oversized.png", make([]byte, (4<<20)+1), ""), 422)
	})
	check(upload("/api/v1/documents", staff, "temporary.png", picture.Bytes(), `{"title":"Uji","category":"dokumen_lainnya","asset_id":"00000000-0000-0000-0000-000000000000"}`), 422)
	files, err := os.ReadDir(os.Getenv("FILE_STORAGE_DIR"))
	if err != nil || len(files) != 0 {
		t.Fatal("file remained after failed document transaction", files, err)
	}
	response := upload(path+"/photos", staff, "one.png", picture.Bytes(), "")
	check(response, 201)
	var photo struct{ ID string }
	if err = json.Unmarshal(response.Body.Bytes(), &photo); err != nil {
		t.Fatal(err)
	}
	check(upload(path+"/photos", staff, "retry.png", picture.Bytes(), ""), 200)
	photoPath := path + "/photos/" + photo.ID
	check(call("GET", photoPath, admin, "", nil), 404)
	original := call("GET", photoPath, staff, "", nil)
	check(original, 200)
	if !bytes.Equal(original.Body.Bytes(), picture.Bytes()) {
		t.Fatal("original image changed")
	}
	thumbnail := call("GET", photoPath+"?size=thumbnail", staff, "", nil)
	check(thumbnail, 200)
	preview, format, err := image.Decode(thumbnail.Body)
	if err != nil || format != "jpeg" || preview.Bounds().Dx() != 280 {
		t.Fatalf("thumbnail %s: %v", format, err)
	}
	meta, _ := json.Marshal(map[string]string{"asset_id": asset, "title": "Pemeriksaan", "category": "dokumen_lainnya"})
	response = upload("/api/v1/documents", staff, "one.png", picture.Bytes(), string(meta))
	check(response, 201)
	var document struct{ ID string }
	if err = json.Unmarshal(response.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	t.Run("vehicle document permissions", func(t *testing.T) {
		var vehicle string
		err := db.QueryRow(ctx, `INSERT INTO assets(inventory_no,name,category_id,unit_id)
    SELECT gen_random_uuid()::text,'Kendaraan pengujian',c.id,u.id FROM categories c CROSS JOIN business_units u
    WHERE c.kind='vehicle' LIMIT 1 RETURNING id`).Scan(&vehicle)
		if err != nil {
			t.Fatal(err)
		}
		vehiclePath := "/api/v1/vehicles/" + vehicle
		registration, _ := json.Marshal(map[string]string{"plate_no": vehicle[:16]})
		check(call("POST", vehiclePath+"/registration", admin, "application/json", registration), 201)
		record := func(token string, previous, reading int, reason string, status int) {
			t.Helper()
			payload, _ := json.Marshal(map[string]any{"previous_km": previous, "reading_km": reading, "reason": reason})
			check(call("POST", vehiclePath+"/odometer", token, "application/json", payload), status)
		}
		record(staff, 0, 100, "", 200)
		record(admin, 0, 150, "", 409)
		record(staff, 100, 90, "Koreksi pembacaan", 422)
		record(admin, 100, 90, "Koreksi pembacaan", 200)
		var history int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE entity_id=$1 AND action='odometer'`, vehicle).Scan(&history); err != nil || history != 2 {
			t.Fatalf("odometer history %d: %v", history, err)
		}
		route := "/api/v1/vehicles/" + vehicle + "/documents"
		check(call("GET", route, staff, "", nil), 403)
		check(upload(route+"/stnk", staff, "rahasia.png", picture.Bytes(), ""), 403)
		response := upload(route+"/bpkb", admin, "rahasia.png", picture.Bytes(), "")
		check(response, 201)
		var saved struct {
			Document string
			Version  string
		}
		if err = json.Unmarshal(response.Body.Bytes(), &saved); err != nil {
			t.Fatal(err)
		}
		file := "/api/v1/documents/" + saved.Document + "/file?version=" + saved.Version
		check(call("GET", file, staff, "", nil), 404)
		original := call("GET", file, admin, "", nil)
		check(original, 200)
		if !bytes.Equal(original.Body.Bytes(), picture.Bytes()) {
			t.Fatal("vehicle document changed")
		}
	})
	draft["document_ids"] = []string{document.ID}
	check(post("PUT", path+"/draft", staff, draft), 200)
	check(post("PUT", path+"/draft", staff, draft), 409)
	check(post("POST", path+"/transition", staff, map[string]string{"action": "cancel", "note": "Pengujian telah selesai"}), 200)
	// Reject reuse of a cancelled draft even when all evidence still exists.
	check(post("PUT", path+"/draft", staff, draft), 409)
}
