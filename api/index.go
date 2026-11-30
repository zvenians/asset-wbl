package handler

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	apiapp "github.com/zvenians/asset-wbl/backend/cmd/api"
)

var (
	initOnce sync.Once
	api      http.Handler
	initErr  error
)

func initialize() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		initErr = context.Canceled
		return
	}
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		initErr = err
		return
	}
	config.MaxConns = 3
	config.MinConns = 0
	config.MaxConnIdleTime = 30 * time.Second
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		initErr = err
		return
	}
	api = apiapp.NewHandler(pool)
}

// Handler is the Vercel Function entrypoint. Rewrites include the original
// route in a private query parameter because the function itself lives at /api.
func Handler(w http.ResponseWriter, r *http.Request) {
	initOnce.Do(initialize)
	if initErr != nil || api == nil {
		http.Error(w, "API belum terhubung ke database", http.StatusServiceUnavailable)
		return
	}
	route := r.URL.Query().Get("__route")
	if route != "" {
		cloned := r.Clone(r.Context())
		cloned.URL = cloneURL(r.URL)
		cloned.URL.Path = "/" + route
		query := cloned.URL.Query()
		query.Del("__route")
		cloned.URL.RawQuery = query.Encode()
		r = cloned
	}
	api.ServeHTTP(w, r)
}

func cloneURL(source *url.URL) *url.URL {
	cloned := *source
	return &cloned
}
