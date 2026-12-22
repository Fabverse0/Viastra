package export

import "testing"

func TestExportYearlyReview(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	a.exec(t, `INSERT INTO reviews (id, user_id, kind, period_start, content, next_focus, created_at, updated_at)
		VALUES ('20000000-0000-7000-8000-000000000001', $1, 'yearly', '2027-01-01', 'Tahun yang baik', 'Sehat',
		        '2027-01-01 03:00:00+00', '2027-01-01 03:00:00+00')`, user)
	wantText(t, "yearly review", a.download(t, token).files["markdown/reviews/2027.md"], `---
type: "review"
id: "20000000-0000-7000-8000-000000000001"
kind: "yearly"
periodStart: "2027-01-01"
periodEnd: "2027-12-31"
nextFocus: "Sehat"
createdAt: "2027-01-01T10:00:00+07:00"
updatedAt: "2027-01-01T10:00:00+07:00"
---

# Yearly review 2027

Next focus: Sehat

Tahun yang baik
`)
}
