package apiapp

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStorageNamespace(t *testing.T) {
	for _, test := range []struct {
		value, want string
		valid       bool
	}{{"", "wbl-demo", true}, {"wbl-preview-enterprise", "wbl-preview-enterprise", true}, {"../production", "", false}, {"other/namespace", "", false}, {"with space", "", false}, {strings.Repeat("a", 81), "", false}} {
		t.Setenv("WBL_STORAGE_PREFIX", test.value)
		got, err := storagePrefix()
		if (err == nil) != test.valid || got != test.want {
			t.Fatalf("prefix %q got=%q err=%v", test.value, got, err)
		}
	}
	t.Setenv("WBL_STORAGE_PREFIX", "wbl-preview-enterprise")
	t.Setenv("WBL_APP_ENV", "local")
	t.Setenv("BLOB_INTERNAL_SECRET", "test-only")
	t.Setenv("BLOB_READ_WRITE_TOKEN", "test-only")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Blob-Path") != "wbl-preview-enterprise/photo-test.png" {
			t.Error("wrong private namespace", r.Header.Get("X-Blob-Path"))
			w.WriteHeader(422)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("missing bridge authorization")
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "simulated-image" {
			t.Error("upload body changed")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"url":"https://test.private.blob.vercel-storage.com/wbl-preview-enterprise/photo-test.png"}`)
	}))
	defer server.Close()
	t.Setenv("BLOB_UPLOAD_URL", server.URL)
	file, err := persistFile(context.Background(), "photo-test.png", "image/png", strings.NewReader("simulated-image"))
	if err != nil || file.size != 15 {
		t.Fatal("isolated upload failed", file.size, err)
	}
}

func TestBlobBridgeIdentityIsLimitedToOwnHTTPSDeployment(t *testing.T) {
	t.Setenv("BLOB_INTERNAL_SECRET", "test-only")
	t.Setenv("VERCEL_URL", "preview.example.vercel.app")
	ctx := context.WithValue(context.Background(), storageIdentityKey{}, "test-request-oidc")
	for _, test := range []struct {
		url     string
		forward bool
	}{{"https://preview.example.vercel.app/api/blob-store", true}, {"https://other.example.vercel.app/api/blob-store", false}, {"http://preview.example.vercel.app/api/blob-store", false}} {
		request, err := http.NewRequest(http.MethodPost, test.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		authorizeBlobBridge(ctx, request)
		if forwarded := request.Header.Get("x-vercel-trusted-oidc-idp-token") != ""; forwarded != test.forward {
			t.Fatal("unexpected OIDC forwarding", test.url)
		}
		if request.Header.Get("Authorization") != "Bearer test-only" {
			t.Fatal("bridge credential missing")
		}
	}
}
