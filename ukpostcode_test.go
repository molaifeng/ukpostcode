package ukpostcode_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/molaifeng/ukpostcode"
)

const testDBPath = "uk_postcodes.db"

func initTestDB(tb testing.TB) {
	tb.Helper()

	if err := ukpostcode.Init(filepath.Join(".", testDBPath)); err != nil {
		tb.Fatalf("Init(%q) returned error: %v", testDBPath, err)
	}
}

func TestMain(m *testing.M) {
	if err := ukpostcode.Init(filepath.Join(".", testDBPath)); err != nil {
		println("test database not available: " + testDBPath)
		os.Exit(1)
	}

	code := m.Run()
	_ = ukpostcode.Close()
	os.Exit(code)
}

func TestLookupRequiresInit(t *testing.T) {
	if err := ukpostcode.Close(); err != nil {
		t.Fatalf("Close() returned error: %v", err)
	}
	t.Cleanup(func() {
		initTestDB(t)
	})

	_, found, err := ukpostcode.Lookup("SW1A 2AA")
	if err == nil {
		t.Fatal("Lookup() error = nil, want initialization error")
	}
	if found {
		t.Fatal("Lookup() found = true, want false")
	}
}

func TestLookup(t *testing.T) {
	tests := []struct {
		name          string
		inputPostcode string
		wantFound     bool
		wantCountry   string
	}{
		{
			name:          "downing street standard format",
			inputPostcode: "SW1A 2AA",
			wantFound:     true,
			wantCountry:   "England",
		},
		{
			name:          "buckingham palace compact lowercase",
			inputPostcode: "sw1a1aa",
			wantFound:     true,
			wantCountry:   "England",
		},
		{
			name:          "mixed case with surrounding spaces",
			inputPostcode: "   sW1a 2aA   ",
			wantFound:     true,
			wantCountry:   "England",
		},
		{
			name:          "unknown postcode",
			inputPostcode: "XYZ 999",
			wantFound:     false,
			wantCountry:   "",
		},
		{
			name:          "empty postcode",
			inputPostcode: "",
			wantFound:     false,
			wantCountry:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, found, err := ukpostcode.Lookup(tt.inputPostcode)

			if err != nil {
				t.Fatalf("Lookup(%q) returned error: %v", tt.inputPostcode, err)
			}

			if found != tt.wantFound {
				t.Errorf("Lookup(%q) found = %v, want %v", tt.inputPostcode, found, tt.wantFound)
			}

			if tt.wantFound && info != nil {
				if info.Country != tt.wantCountry {
					t.Errorf("Lookup(%q) Country = %q, want %q", tt.inputPostcode, info.Country, tt.wantCountry)
				}

				t.Logf("[Data Log] Postcode: %s, Line1(Ward): %q, Line2(District): %q, TownCity: %q",
					info.Postcode, info.Line1, info.Line2, info.TownCity)

				if info.Latitude == 0.0 || info.Longitude == 0.0 {
					t.Errorf("Lookup(%q) returned zero coordinates", tt.inputPostcode)
				}
			}
		})
	}
}

// ExampleLookup shows a basic lookup.
func ExampleLookup() {
	info, found, err := ukpostcode.Lookup("SW1A 2AA")
	if err != nil || !found {
		return
	}

	fmt.Println(info.Postcode)
	fmt.Println(info.Country)

	// Output:
	// SW1A 2AA
	// England
}

func BenchmarkLookup(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		info, found, err := ukpostcode.Lookup("SW1A 2AA")
		if err != nil {
			b.Fatalf("Lookup() returned error: %v", err)
		}
		if !found {
			b.Fatal("Lookup() found = false, want true")
		}
		if info == nil {
			b.Fatal("Lookup() info = nil, want non-nil")
		}
	}
}

func BenchmarkLookupParallel(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			info, found, err := ukpostcode.Lookup("SW1A 2AA")
			if err != nil {
				b.Fatalf("Lookup() returned error: %v", err)
			}
			if !found {
				b.Fatal("Lookup() found = false, want true")
			}
			if info == nil {
				b.Fatal("Lookup() info = nil, want non-nil")
			}
		}
	})
}
