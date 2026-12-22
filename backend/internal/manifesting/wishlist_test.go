package manifesting_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/manifesting"
)

const wishlistPath = "/api/wishlist"

func (p *person) wish(t *testing.T, body string) string {
	t.Helper()
	return wishlistPath + "/" + p.create(t, wishlistPath, body)
}

func (p *person) getWish(t *testing.T, path string) manifesting.WishlistItem {
	t.Helper()
	return decode[manifesting.WishlistItem](t, p.send(t, http.MethodGet, path, "", 200))
}

func (p *person) editWish(t *testing.T, path, body string) manifesting.WishlistItem {
	t.Helper()
	return decode[manifesting.WishlistItem](t, p.patch(t, path, body))
}

func (p *person) wantWishes(t *testing.T, query string, want ...string) {
	t.Helper()
	body := decode[struct{ Items []manifesting.WishlistItem }](t, p.send(t, http.MethodGet, wishlistPath+query, "", 200))
	if body.Items == nil {
		t.Fatal("items must be an array")
	}
	got := make([]string, 0, len(want))
	for _, item := range body.Items {
		got = append(got, item.Title)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: titles = %q, want %q", query, got, want)
	}
}

func (p *person) wantLocked(t *testing.T, path string, want bool, when string) {
	t.Helper()
	if got := p.getWish(t, path); got.Locked != want {
		t.Fatalf("%s: locked = %v, want %v (goal %+v)", when, got.Locked, want, got.RewardGoal)
	}
}

func TestRewardIsLockedUntilItsGoalIsCompleted(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	goal := p.addGoal(t, "Run a marathon")
	free := p.wish(t, `{"title":"Book"}`)
	p.wantLocked(t, free, false, "without a goal")
	path := p.wish(t, `{"title":"Watch","rewardGoalId":"`+goal+`"}`)
	p.wantLocked(t, path, true, "active goal")
	if got := p.getWish(t, path); got.RewardGoal == nil || got.RewardGoal.Title != "Run a marathon" || got.RewardGoal.Status != "active" {
		t.Fatalf("reward goal = %+v", got.RewardGoal)
	}

	for _, step := range []struct {
		goal   string
		locked bool
	}{
		{`{"status":"completed"}`, false},
		{`{"archived":true}`, false}, // A completed goal stays completed in the archive.
		{`{"archived":false}`, false},
		{`{"status":"active"}`, true},
		{`{"archived":true}`, true},
		{`{"archived":false}`, true},
		{`{"status":"cancelled"}`, true},
		{`{"status":"active"}`, true},
		{`{"status":"completed"}`, false},
	} {
		p.setGoal(t, goal, step.goal)
		p.wantLocked(t, path, step.locked, step.goal)
	}
	// The list applies the same rule.
	p.setGoal(t, goal, `{"status":"active"}`)
	list := decode[struct{ Items []manifesting.WishlistItem }](t, p.send(t, http.MethodGet, wishlistPath, "", 200)).Items
	if len(list) != 2 || !list[0].Locked || list[1].Locked {
		t.Fatalf("list = %+v", list)
	}
}

func TestLockedRewardCannotBeFulfilled(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	goal, second := p.addGoal(t, "First"), p.addGoal(t, "Second")
	path := p.wish(t, `{"title":"Watch","rewardGoalId":"`+goal+`"}`)
	refused := func(body string) {
		t.Helper()
		before := p.getWish(t, path)
		p.refuse(t, http.MethodPatch, path, body, 409, "reward_locked")
		if after := p.getWish(t, path); after.Title != before.Title || !after.UpdatedAt.Equal(before.UpdatedAt) {
			t.Fatalf("a refused request changed the item: %+v", after)
		}
	}
	refused(`{"title":"Changed","fulfilled":true}`)
	p.setGoal(t, goal, `{"status":"cancelled"}`)
	refused(`{"fulfilled":true}`)
	p.setGoal(t, goal, `{"status":"completed"}`)
	if got := p.editWish(t, path, `{"fulfilled":true}`); got.FulfilledAt == nil || got.Locked {
		t.Fatalf("fulfilled = %+v", got)
	}

	// The purchase happened, so reopening the goal locks the reward but does not
	// take the purchase back, and other fields can still change.
	p.setGoal(t, goal, `{"status":"active"}`)
	if got := p.editWish(t, path, `{"title":"New watch","fulfilled":true}`); got.FulfilledAt == nil || !got.Locked || got.Title != "New watch" {
		t.Fatalf("after reopening = %+v", got)
	}
	refused(`{"rewardGoalId":"` + second + `"}`)
	if got := p.editWish(t, path, `{"fulfilled":false}`); got.FulfilledAt != nil {
		t.Fatalf("undone = %+v", got)
	}
	refused(`{"fulfilled":true}`)
	// Unlinking the goal is the way out, also in the same request.
	if got := p.editWish(t, path, `{"rewardGoalId":null,"fulfilled":true}`); got.FulfilledAt == nil || got.Locked || got.RewardGoal != nil {
		t.Fatalf("unlinked = %+v", got)
	}
}

func TestRewardGoalMustBeUsable(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	foreign := other.addGoal(t, "Foreign")
	goal := p.addGoal(t, "Goal")
	path := p.wish(t, `{"title":"Watch"}`)
	refuse := func(goalID string, status int, code string) {
		t.Helper()
		p.refuse(t, http.MethodPost, wishlistPath, `{"title":"x","rewardGoalId":"`+goalID+`"}`, status, code)
		p.refuse(t, http.MethodPatch, path, `{"rewardGoalId":"`+goalID+`"}`, status, code)
	}
	refuse(foreign, 404, "not_found")
	refuse(missingID, 404, "not_found")
	refuse("nope", 422, "invalid_reward_goal_id")
	p.setGoal(t, goal, `{"status":"cancelled"}`)
	refuse(goal, 409, "goal_cancelled")
	p.setGoal(t, goal, `{"status":"completed"}`)
	p.editWish(t, path, `{"rewardGoalId":"`+goal+`"}`)
	p.setGoal(t, goal, `{"archived":true}`)
	p.refuse(t, http.MethodPost, wishlistPath, `{"title":"x","rewardGoalId":"`+goal+`"}`, 409, "goal_archived")
	// A client that sends the stored link along does not lose its edit.
	if got := p.editWish(t, path, `{"title":"Kept","rewardGoalId":"`+goal+`"}`); got.Title != "Kept" || got.RewardGoal == nil || got.RewardGoal.ArchivedAt == nil {
		t.Fatalf("kept = %+v", got)
	}
	p.wantWishes(t, "", "Kept")
}

func TestWishlistFields(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	p.wantWishes(t, "")
	path := p.wish(t, `{"title":" Camera ","description":"# Why","url":" https://shop.example/camera?a=1 ","estimatedPrice":123456789012.10}`)
	rec := p.send(t, http.MethodGet, path, "", 200)
	got := decode[manifesting.WishlistItem](t, rec)
	if got.Title != "Camera" || got.Description != "# Why" || got.URL.String != "https://shop.example/camera?a=1" ||
		got.FulfilledAt != nil || got.PromotedGoal != nil || got.ArchivedAt != nil {
		t.Fatalf("item = %+v", got)
	}
	// Exact, and a number rather than a string.
	if !strings.Contains(rec.Body.String(), `"estimatedPrice":123456789012.10`) {
		t.Fatalf("body = %s", rec.Body)
	}
	cleared := p.editWish(t, path, `{"url":null,"estimatedPrice":null}`)
	if cleared.URL.Valid || cleared.EstimatedPrice.Valid || cleared.Description != "# Why" {
		t.Fatalf("cleared = %+v", cleared)
	}
	if same := p.editWish(t, path, `{}`); !same.UpdatedAt.Equal(cleared.UpdatedAt) {
		t.Fatal("an empty edit changed the item")
	}

	for body, code := range map[string]string{
		`"title":""`: "invalid_title", `"title":"a\nb"`: "invalid_title", `"title":"` + strings.Repeat("a", 201) + `"`: "invalid_title",
		`"description":"` + strings.Repeat("a", 10001) + `"`: "invalid_description", `"description":"\u0000"`: "invalid_description",
		`"url":"javascript:alert(1)"`: "invalid_url", `"url":"https://me:secret@shop.example"`: "invalid_url", `"url":""`: "invalid_url",
		`"estimatedPrice":0`: "invalid_estimated_price", `"estimatedPrice":-1`: "invalid_estimated_price",
		`"estimatedPrice":1.001`: "invalid_estimated_price", `"estimatedPrice":"5"`: "invalid_estimated_price",
		`"estimatedPrice":1000000000000`: "invalid_estimated_price",
	} {
		p.refuse(t, http.MethodPatch, path, `{`+body+`}`, 422, code)
		if code != "invalid_title" {
			body = `"title":"x",` + body
		}
		p.refuse(t, http.MethodPost, wishlistPath, `{`+body+`}`, 422, code)
	}
	p.refuse(t, http.MethodPost, wishlistPath, `{}`, 422, "invalid_title")
	for _, body := range []string{`{"title":"a","fulfilled":true}`, `{"title":"a","locked":false}`, `{"title":null}`, `{"title":"a"}{}`} {
		p.refuse(t, http.MethodPost, wishlistPath, body, 400, "invalid_json")
	}
	for _, query := range []string{"?archived=1", "?fulfilled=maybe"} {
		p.refuse(t, http.MethodGet, wishlistPath+query, "", 422, "invalid_"+strings.TrimPrefix(query[:strings.Index(query, "=")], "?"))
	}

	for _, target := range []string{path, wishlistPath + "/" + missingID, wishlistPath + "/nope"} {
		other.refuse(t, http.MethodGet, target, "", 404, "not_found")
		other.refuse(t, http.MethodPatch, target, `{"title":"stolen"}`, 404, "not_found")
		other.refuse(t, http.MethodPost, target+"/promote", promotion(other.area, ""), 404, "not_found")
	}
	other.wantWishes(t, "")
	p.wantWishes(t, "", "Camera")
}

func TestWishlistFiltersAndOrder(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	paths := map[string]string{}
	for _, title := range []string{"A", "B", "C", "D"} {
		paths[title] = p.wish(t, `{"title":"`+title+`"}`)
	}
	p.editWish(t, paths["B"], `{"fulfilled":true}`)
	first := p.editWish(t, paths["A"], `{"fulfilled":true}`)
	if again := p.editWish(t, paths["A"], `{"fulfilled":true}`); !again.FulfilledAt.Equal(*first.FulfilledAt) {
		t.Fatal("fulfilling again moved the time")
	}
	p.editWish(t, paths["D"], `{"archived":true}`)
	p.wantWishes(t, "", "C", "A", "B")
	p.wantWishes(t, "?fulfilled=false", "C")
	p.wantWishes(t, "?fulfilled=true", "A", "B")
	p.wantWishes(t, "?archived=true", "D")
	p.wantWishes(t, "?archived=true&fulfilled=true")
	p.editWish(t, paths["D"], `{"archived":false}`)
	p.wantWishes(t, "?fulfilled=false", "D", "C")
	if n := a.count(t, `SELECT count(*) FROM timeline_events WHERE event_type = 'wishlist.fulfilled'`); n != 2 {
		t.Fatalf("fulfilled events = %d, want 2", n)
	}
}
