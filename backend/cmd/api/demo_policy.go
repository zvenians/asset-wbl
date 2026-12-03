package apiapp

import (
	"context"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
)

func simulationAllowed(ctx context.Context, tx pgx.Tx) bool {
	if os.Getenv("WBL_DISPOSAL_POLICY") != "demo-opening-v1" {
		return false
	}
	env := os.Getenv("WBL_APP_ENV")
	switch env {
	case "local", "preview":
		return os.Getenv("VERCEL_ENV") != "production"
	case "management-demo":
		id := os.Getenv("WBL_DEMO_ENV_ID")
		host := os.Getenv("WBL_PRIVATE_STORE_HOST")
		if !disposalUUID.MatchString(id) || !strings.HasSuffix(host, ".private.blob.vercel-storage.com") || blobUploadEndpoint() == "" {
			return false
		}
		var valid bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wbl_demo_environment_binding WHERE singleton AND environment_id=$1 AND private_store_host=$2)`, id, host).Scan(&valid)
		return err == nil && valid
	default:
		return false
	}
}
