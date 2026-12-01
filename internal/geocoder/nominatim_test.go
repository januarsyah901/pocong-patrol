package geocoder

import (
	"context"
	"testing"
)

func TestNominatimSkipsUnnamedAlleys(t *testing.T) {
	n := &Nominatim{}
	for _, query := range []string{"Gang 3", "depan gang 3", "  DKT  GG. III  ", "gang"} {
		if _, found, err := n.Geocode(context.Background(), query); found || err != nil {
			t.Errorf("Geocode(%q): found = %t, err = %v", query, found, err)
		}
	}
	for _, query := range []string{"gang 3 jalan kaliurang", "gang melati", "jalan kaliurang km 9"} {
		if unnamedAlley.MatchString(query) {
			t.Errorf("%q includes an address qualifier and should be searchable", query)
		}
	}
}
