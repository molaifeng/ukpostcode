package main

import (
	"archive/zip"
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // Pure Go SQLite driver.
)

const (
	downloadURL = "https://www.doogal.co.uk/files/postcodes.zip"
	zipPath     = "postcodes.zip"
	dbPath      = "uk_postcodes.db"
)

func main() {
	log.Println("1. Checking source archive...")
	if err := ensureZipFile(downloadURL, zipPath); err != nil {
		log.Fatalf("prepare source archive failed: %v", err)
	}

	log.Println("2. Extracting the CSV file...")
	csvFile, err := extractCSV(zipPath)
	if err != nil {
		log.Fatalf("extract failed: %v", err)
	}
	defer os.Remove(csvFile) // Remove the extracted temporary CSV.

	log.Println("3. Initializing the SQLite database and schema...")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatalf("database open failed: %v", err)
	}
	defer db.Close()

	if err := applyImportPragmas(db); err != nil {
		log.Fatalf("apply import pragmas failed: %v", err)
	}

	if err := createTable(db); err != nil {
		log.Fatalf("schema creation failed: %v", err)
	}

	log.Println("4. Importing CSV data into SQLite and filtering inactive postcodes...")
	if err := importCSVToSQLite(db, csvFile); err != nil {
		log.Fatalf("data import failed: %v", err)
	}

	log.Printf("done: SQLite database created at %s\n", dbPath)
}

func ensureZipFile(url, path string) error {
	if _, err := os.Stat(path); err == nil {
		log.Printf("using existing archive: %s", path)
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	log.Printf("downloading archive from %s", url)
	return downloadFile(url, path)
}

func applyImportPragmas(db *sql.DB) error {
	_, err := db.Exec(`
		PRAGMA synchronous = OFF;
		PRAGMA temp_store = MEMORY;
		PRAGMA cache_size = -200000;
	`)
	return err
}

func downloadFile(url, filepath string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}

	out, err := os.Create(filepath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

func extractCSV(zipFile string) (string, error) {
	r, err := zip.OpenReader(zipFile)
	if err != nil {
		return "", err
	}
	defer r.Close()

	for _, f := range r.File {
		if filepath.Ext(f.Name) == ".csv" {
			rc, err := f.Open()
			if err != nil {
				return "", err
			}
			defer rc.Close()

			targetFile := "temp_postcodes.csv"
			out, err := os.Create(targetFile)
			if err != nil {
				return "", err
			}
			defer out.Close()

			if _, err = io.Copy(out, rc); err != nil {
				return "", err
			}
			return targetFile, nil
		}
	}
	return "", os.ErrNotExist
}

func createTable(db *sql.DB) error {
	ddl := `
	CREATE TABLE IF NOT EXISTS uk_postcodes (
		postcode_key      TEXT PRIMARY KEY,
		postcode_display  TEXT NOT NULL DEFAULT '',
		is_in_use         INTEGER NOT NULL DEFAULT 1,
		line1             TEXT NOT NULL DEFAULT '',
		line2             TEXT NOT NULL DEFAULT '',
		line3             TEXT NOT NULL DEFAULT '',
		town_city         TEXT NOT NULL DEFAULT '',
		county            TEXT NOT NULL DEFAULT '',
		country           TEXT NOT NULL DEFAULT '',
		uprn              TEXT NOT NULL DEFAULT '',
		udprn             TEXT NOT NULL DEFAULT '',
		latitude          REAL NOT NULL DEFAULT 0.0,
		longitude         REAL NOT NULL DEFAULT 0.0,
		provider_metadata TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_postcodes_uprn ON uk_postcodes(uprn) WHERE uprn != '';
	`
	_, err := db.Exec(ddl)
	return err
}

func importCSVToSQLite(db *sql.DB, csvPath string) error {
	file, err := os.Open(csvPath)
	if err != nil {
		return err
	}
	defer file.Close()

	reader := csv.NewReader(file)

	// Read the header row and build a column index map.
	headers, err := reader.Read()
	if err != nil {
		return err
	}
	hMap := make(map[string]int)
	for i, h := range headers {
		hMap[h] = i
	}

	// Use an explicit transaction for bulk inserts.
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	stmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO uk_postcodes 
		(postcode_key, postcode_display, is_in_use, line1, line2, line3, town_city, county, country, uprn, udprn, latitude, longitude, provider_metadata) 
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer stmt.Close()

	count := 0
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			tx.Rollback()
			return err
		}

		// Skip postcodes that are no longer in use.
		if strings.ToUpper(row[hMap["In Use?"]]) == "NO" {
			continue
		}

		rawPostcode := row[hMap["Postcode"]]
		postcodeKey := strings.ReplaceAll(strings.ToUpper(rawPostcode), " ", "")

		// Execute the bulk insert.
		_, err = stmt.Exec(
			postcodeKey,
			rawPostcode,
			1, // is_in_use
			row[hMap["Ward"]],
			row[hMap["District"]],
			row[hMap["Built up area"]],
			row[hMap["Local authority"]],
			row[hMap["County"]],
			row[hMap["Country"]],
			row[hMap["UPRNs"]], // Keep the source value as-is.
			csvValue(row, hMap, "UDPRN"),
			row[hMap["Latitude"]],
			row[hMap["Longitude"]],
			row[hMap["FixPhrase"]], // Store the source phrase as metadata.
		)
		if err != nil {
			tx.Rollback()
			return err
		}

		count++
		if count%50000 == 0 {
			log.Printf("processed %d rows...", count)
		}
	}

	// Commit the transaction.
	if err := tx.Commit(); err != nil {
		return err
	}
	log.Printf("imported %d active postcodes", count)
	return nil
}

func csvValue(row []string, hMap map[string]int, column string) string {
	idx, ok := hMap[column]
	if !ok || idx < 0 || idx >= len(row) {
		return ""
	}

	return row[idx]
}
