package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

type scanRequest struct {
	Barcode string `json:"barcode"`
}

type offResponse struct {
	Status  int `json:"status"`
	Product struct {
		ProductName string `json:"product_name"`
	} `json:"product"`
}

func main() {
	// Read server and database settings from environment with local defaults.
	port := getEnv("PORT", "8080")
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_USER", "app"),
		getEnv("DB_PASSWORD", "app"),
		getEnv("DB_NAME", "barcodes"),
	)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("db open error: %v", err)
	}
	defer db.Close()

	// Wait for PostgreSQL to accept connections before running schema setup.
	for i := 0; i < 15; i++ {
		if err = db.Ping(); err == nil {
			break
		}
		time.Sleep(1 * time.Second)
	}
	if err != nil {
		log.Fatalf("db ping error: %v", err)
	}

	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS products (
			id SERIAL PRIMARY KEY,
			barcode VARCHAR(64) UNIQUE NOT NULL,
			name TEXT NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		log.Fatalf("create table error: %v", err)
	}

	httpClient := &http.Client{Timeout: 8 * time.Second}

	http.HandleFunc("/api/v1/scan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, `{"ok":false,"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
			return
		}

		var req scanRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json"})
			return
		}

		barcode := strings.TrimSpace(req.Barcode)
		if barcode == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "empty_barcode"})
			return
		}

		// Look up product metadata in OpenFoodFacts using the request context.
		url := fmt.Sprintf("https://world.openfoodfacts.org/api/v2/product/%s.json", barcode)
		httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "request_build_failed"})
			return
		}
		httpReq.Header.Set("User-Agent", "ESP32BarcodeScannerPrototype/1.0")

		resp, err := httpClient.Do(httpReq)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "openfoodfacts_unreachable"})
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not_found"})
			return
		}

		var off offResponse
		if err := json.NewDecoder(resp.Body).Decode(&off); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "invalid_off_response"})
			return
		}

		name := strings.TrimSpace(off.Product.ProductName)
		if off.Status != 1 || name == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "product_not_found"})
			return
		}

		// Upsert scanned product so repeated scans refresh the name cleanly.
		_, err = db.Exec(`
			INSERT INTO products (barcode, name)
			VALUES ($1, $2)
			ON CONFLICT (barcode) DO UPDATE SET name = EXCLUDED.name
		`, barcode, name)
		if err != nil {
			log.Printf("db insert error: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "db_save_failed"})
			return
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"barcode": barcode,
			"name":    name,
		})
	})

	log.Printf("listening on :%s", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	// Buffer JSON encoding so failures return a clean error status.
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(payload); err != nil {
		http.Error(w, `{"ok":false,"error":"encode_failed"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
