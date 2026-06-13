package ukpostcode

import (
	"database/sql"
	"errors"

	_ "modernc.org/sqlite" // Pure Go SQLite driver.
)

var errNotInitialized = errors.New("ukpostcode: database not initialized")

const lookupQuery = `
		SELECT postcode_display, line1, line2, line3, town_city, county, country, COALESCE(uprn, ''), COALESCE(udprn, ''), latitude, longitude, provider_metadata
		FROM uk_postcodes
		WHERE postcode_key = ? LIMIT 1
	`

// db holds the package-level database handle.
var db *sql.DB

var lookupStmt *sql.Stmt

// PostcodeInfo describes a postcode lookup result.
type PostcodeInfo struct {
	Postcode     string  `json:"postcode"`
	Line1        string  `json:"line1"`
	Line2        string  `json:"line2"`
	Line3        string  `json:"line3"`
	TownCity     string  `json:"town_city"`
	County       string  `json:"county"`
	Country      string  `json:"country"`
	UPRN         *string `json:"uprn,omitempty"`
	UDPRN        *string `json:"udprn,omitempty"`
	Latitude     float64 `json:"latitude"`
	Longitude    float64 `json:"longitude"`
	ProviderMeta string  `json:"provider_metadata"`
}

// Init opens the SQLite database used by package-level lookups.
func Init(dbPath string) error {
	if db != nil {
		if err := db.Close(); err != nil {
			return err
		}
		db = nil
	}

	openedDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}

	openedDB.SetMaxOpenConns(100)
	openedDB.SetMaxIdleConns(10)

	stmt, err := openedDB.Prepare(lookupQuery)
	if err != nil {
		_ = openedDB.Close()
		return err
	}

	if err := openedDB.Ping(); err != nil {
		_ = stmt.Close()
		_ = openedDB.Close()
		return err
	}

	db = openedDB
	lookupStmt = stmt
	return nil
}

// Close closes the package-level database handle.
func Close() error {
	if lookupStmt != nil {
		if err := lookupStmt.Close(); err != nil {
			return err
		}
		lookupStmt = nil
	}

	if db == nil {
		return nil
	}

	err := db.Close()
	db = nil
	return err
}

// Lookup returns postcode details for the given postcode string.
func Lookup(postcode string) (*PostcodeInfo, bool, error) {
	if db == nil {
		return nil, false, errNotInitialized
	}
	if lookupStmt == nil {
		return nil, false, errNotInitialized
	}

	key := normalizePostcode(postcode)

	var info PostcodeInfo
	var uprn, udprn string

	err := lookupStmt.QueryRow(key).Scan(
		&info.Postcode,
		&info.Line1,
		&info.Line2,
		&info.Line3,
		&info.TownCity,
		&info.County,
		&info.Country,
		&uprn,
		&udprn,
		&info.Latitude,
		&info.Longitude,
		&info.ProviderMeta,
	)

	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}

	if uprn != "" {
		info.UPRN = &uprn
	}
	if udprn != "" {
		info.UDPRN = &udprn
	}

	return &info, true, nil
}

func normalizePostcode(postcode string) string {
	needsNormalization := false
	for i := 0; i < len(postcode); i++ {
		if postcode[i] == ' ' || (postcode[i] >= 'a' && postcode[i] <= 'z') {
			needsNormalization = true
			break
		}
	}
	if !needsNormalization {
		return postcode
	}

	buf := make([]byte, 0, len(postcode))
	for i := 0; i < len(postcode); i++ {
		c := postcode[i]
		if c == ' ' {
			continue
		}
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		buf = append(buf, c)
	}

	return string(buf)
}
