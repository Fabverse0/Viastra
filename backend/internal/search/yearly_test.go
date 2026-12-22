package search_test

import (
	"strings"
	"testing"
)

func TestSearchFindsYearlyReviews(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	id := p.addReview(t, "yearly", "2027-01-01", "Setahun penuh kebugaran.", "")
	body := p.get(t, p.token, "q=kebugaran&types=review").Body.String()
	for _, want := range []string{`"id":"` + id.String() + `"`, `"kind":"yearly"`, `"date":"2027-01-01"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("response = %s, want %s", body, want)
		}
	}
}
