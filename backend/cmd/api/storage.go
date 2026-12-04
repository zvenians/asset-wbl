package apiapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type storedFile struct {
	key, path, sha256 string
	size              int64
}

var storageClient = &http.Client{Timeout: 30 * time.Second}

type storageIdentityKey struct{}

func authorizeBlobBridge(ctx context.Context, request *http.Request) {
	request.Header.Set("Authorization", "Bearer "+os.Getenv("BLOB_INTERNAL_SECRET"))
	if request.URL.Scheme != "https" || !strings.EqualFold(request.URL.Hostname(), os.Getenv("VERCEL_URL")) {
		return
	}
	if token, ok := ctx.Value(storageIdentityKey{}).(string); ok && token != "" {
		request.Header.Set("x-vercel-trusted-oidc-idp-token", token)
	}
}

var storagePrefixPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,79}$`)

func storagePrefix() (string, error) {
	prefix := os.Getenv("WBL_STORAGE_PREFIX")
	if prefix == "" {
		return "wbl-demo", nil
	}
	if !storagePrefixPattern.MatchString(prefix) {
		return "", errors.New("invalid storage namespace")
	}
	return prefix, nil
}

// Reserve space for multipart metadata below the Vercel Functions payload ceiling.
func attachmentLimit(localMiB int) int64 {
	if os.Getenv("VERCEL") != "" || blobUploadEndpoint() != "" {
		return int64(min(localMiB, 4)) << 20
	}
	return int64(localMiB) << 20
}

func uploadLimits(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, map[string]int64{"photo": attachmentLimit(8), "document": attachmentLimit(20), "spreadsheet": attachmentLimit(6)})
}

func persistFile(ctx context.Context, key, contentType string, source io.Reader) (storedFile, error) {
	if (os.Getenv("VERCEL") != "" || os.Getenv("WBL_APP_ENV") == "management-demo") && blobUploadEndpoint() == "" {
		return storedFile{}, errors.New("private blob storage is not configured")
	}
	if endpoint := blobUploadEndpoint(); endpoint != "" {
		prefix, err := storagePrefix()
		if err != nil {
			return storedFile{}, err
		}
		body, err := io.ReadAll(source)
		if err != nil || len(body) == 0 {
			return storedFile{}, errors.New("empty upload")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return storedFile{}, err
		}
		authorizeBlobBridge(ctx, req)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("X-Blob-Path", prefix+"/"+key)
		response, err := storageClient.Do(req)
		if err != nil {
			return storedFile{}, err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return storedFile{}, fmt.Errorf("blob upload returned %d", response.StatusCode)
		}
		var result struct {
			URL string `json:"url"`
		}
		if json.NewDecoder(response.Body).Decode(&result) != nil || result.URL == "" {
			return storedFile{}, errors.New("invalid blob response")
		}
		if os.Getenv("WBL_APP_ENV") == "management-demo" {
			parsed, parseErr := url.Parse(result.URL)
			if parseErr != nil || parsed.Scheme != "https" || parsed.Hostname() != os.Getenv("WBL_PRIVATE_STORE_HOST") {
				return storedFile{}, errors.New("private store binding does not match")
			}
		}
		hash := sha256.Sum256(body)
		return storedFile{key: result.URL, size: int64(len(body)), sha256: hex.EncodeToString(hash[:])}, nil
	}

	root := os.Getenv("FILE_STORAGE_DIR")
	if root == "" {
		root = "./private-files"
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return storedFile{}, err
	}
	target := filepath.Join(root, key)
	destination, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return storedFile{}, err
	}
	hash := sha256.New()
	size, copyErr := io.Copy(io.MultiWriter(destination, hash), source)
	closeErr := destination.Close()
	if copyErr != nil || closeErr != nil || size == 0 {
		_ = os.Remove(target)
		return storedFile{}, errors.New("file write failed")
	}
	return storedFile{key: key, path: target, size: size, sha256: hex.EncodeToString(hash.Sum(nil))}, nil
}

func blobUploadEndpoint() string {
	if os.Getenv("BLOB_INTERNAL_SECRET") == "" || os.Getenv("BLOB_READ_WRITE_TOKEN") == "" {
		return ""
	}
	if configured := os.Getenv("BLOB_UPLOAD_URL"); configured != "" {
		return configured
	}
	host := os.Getenv("VERCEL_URL")
	if host == "" {
		return ""
	}
	return "https://" + host + "/api/blob-store"
}

func removeStoredFile(ctx context.Context, file storedFile) {
	if file.path != "" {
		_ = os.Remove(file.path)
		return
	}
	if !strings.HasPrefix(file.key, "https://") || blobUploadEndpoint() == "" {
		return
	}
	body, _ := json.Marshal(map[string]string{"url": file.key})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, blobUploadEndpoint(), bytes.NewReader(body))
	if err != nil {
		return
	}
	authorizeBlobBridge(ctx, req)
	req.Header.Set("Content-Type", "application/json")
	response, err := storageClient.Do(req)
	if err == nil {
		response.Body.Close()
	}
}

func openStoredFile(ctx context.Context, key string) (io.ReadCloser, error) {
	if strings.HasPrefix(key, "https://") {
		parsed, err := url.Parse(key)
		if err != nil || parsed.Scheme != "https" || parsed.User != nil || parsed.Port() != "" || (os.Getenv("WBL_APP_ENV") == "management-demo" && parsed.Hostname() != os.Getenv("WBL_PRIVATE_STORE_HOST")) || !strings.HasSuffix(parsed.Hostname(), ".private.blob.vercel-storage.com") {
			return nil, errors.New("invalid private blob URL")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, key, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+os.Getenv("BLOB_READ_WRITE_TOKEN"))
		response, err := storageClient.Do(req)
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return nil, fmt.Errorf("blob read returned %d", response.StatusCode)
		}
		return response.Body, nil
	}
	root := os.Getenv("FILE_STORAGE_DIR")
	if root == "" {
		root = "./private-files"
	}
	if !filepath.IsLocal(key) || filepath.Base(key) != key || os.Getenv("WBL_APP_ENV") == "management-demo" {
		return nil, errors.New("invalid local storage key")
	}
	return os.Open(filepath.Join(root, key))
}
