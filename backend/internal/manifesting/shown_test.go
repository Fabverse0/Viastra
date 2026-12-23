package manifesting_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/manifesting"
)

// The gap that ADR 0017 names: an older affirmation comes back from the archive
// after the morning message and before the app is opened.
func TestRecordShownKeepsTheSentAffirmation(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	a.now = at(t, "2027-03-01 12:00:00")
	old := p.affirm(t, "Old")
	p.affirm(t, "New")
	other.affirm(t, "Theirs")
	p.send(t, http.MethodPatch, old, `{"archived":true}`, 200)

	morning := at(t, "2027-03-05 06:30:00")
	service := manifesting.NewService(a.db, nil, func() time.Time { return morning })
	user, _, err := a.auth.Authenticate(t.Context(), p.token)
	if err != nil {
		t.Fatal(err)
	}
	stranger, _, err := a.auth.Authenticate(t.Context(), other.token)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := service.PeekAffirmation(t.Context(), user, morning)
	if err != nil || sent == nil || sent.Content != "New" {
		t.Fatalf("PeekAffirmation() = %+v, %v", sent, err)
	}
	// Nobody else can give the affirmation its turn.
	if err := service.RecordShown(t.Context(), stranger.ID, sent.ID, morning); err != nil {
		t.Fatal(err)
	}
	p.send(t, http.MethodPatch, old, `{"archived":false}`, 200)
	if again, err := service.PeekAffirmation(t.Context(), user, morning); err != nil || again.Content != "Old" {
		t.Fatalf("before recording = %+v, %v, want the restored one", again, err)
	}
	if err := service.RecordShown(t.Context(), user.ID, sent.ID, morning); err != nil {
		t.Fatal(err)
	}
	a.now = at(t, "2027-03-05 09:00:00")
	if got := p.today(t); got != "New" {
		t.Errorf("the app shows %q, want the one that was sent", got)
	}
}
