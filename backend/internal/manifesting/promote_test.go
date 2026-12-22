package manifesting_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/manifesting"
)

func promotion(area, extra string) string {
	return `{"areaId":"` + area + `","startDate":"2027-01-01","endDate":"2027-12-31","progressType":"manual"` + extra + `}`
}

func (p *person) goalCount(t *testing.T) int {
	t.Helper()
	return p.count(t, `SELECT count(*) FROM goals`)
}

type goalBody struct {
	AreaID, Title, Description, Status, ProgressType, Unit string
	TargetValue                                            float64
}

func TestPromoteMakesOneGoal(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	path := p.wish(t, `{"title":"Camera","description":"For the trip","estimatedPrice":1500.50}`)
	got := decode[manifesting.WishlistItem](t, p.send(t, http.MethodPost, path+"/promote", promotion(p.area, ""), 200))
	if got.PromotedGoal == nil || got.PromotedGoal.Title != "Camera" || got.PromotedGoal.Status != "active" || got.FulfilledAt != nil || got.Locked {
		t.Fatalf("promoted = %+v", got)
	}
	goal := decode[goalBody](t, p.send(t, http.MethodGet, "/api/goals/"+got.PromotedGoal.ID.String(), "", 200))
	if goal.AreaID != p.area || goal.Description != "For the trip" || goal.ProgressType != "manual" {
		t.Fatalf("goal = %+v", goal)
	}
	p.refuse(t, http.MethodPost, path+"/promote", promotion(p.area, ""), 409, "already_promoted")
	// Giving up on the goal does not make room for a second one.
	p.setGoal(t, got.PromotedGoal.ID.String(), `{"status":"cancelled"}`)
	p.refuse(t, http.MethodPost, path+"/promote", promotion(p.area, ""), 409, "already_promoted")
	if n := p.goalCount(t); n != 1 {
		t.Fatalf("goals = %d, want 1", n)
	}

	// The price is the obvious target of a savings goal.
	savings := p.wish(t, `{"title":"Laptop","estimatedPrice":1500.50}`)
	body := `{"areaId":"` + p.area + `","title":"Save for it","description":"","startDate":"2027-01-01","endDate":"2027-12-31","progressType":"target","unit":"USD"`
	got = decode[manifesting.WishlistItem](t, p.send(t, http.MethodPost, savings+"/promote", body+`}`, 200))
	goal = decode[goalBody](t, p.send(t, http.MethodGet, "/api/goals/"+got.PromotedGoal.ID.String(), "", 200))
	if goal.Title != "Save for it" || goal.TargetValue != 1500.5 || goal.Unit != "USD" {
		t.Fatalf("savings goal = %+v", goal)
	}
	own := p.wish(t, `{"title":"Phone","estimatedPrice":10}`)
	got = decode[manifesting.WishlistItem](t, p.send(t, http.MethodPost, own+"/promote", body+`,"targetValue":25.5}`, 200))
	if goal = decode[goalBody](t, p.send(t, http.MethodGet, "/api/goals/"+got.PromotedGoal.ID.String(), "", 200)); goal.TargetValue != 25.5 {
		t.Fatalf("target = %v, want 25.5", goal.TargetValue)
	}
}

func TestConcurrentPromotionsMakeOneGoal(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	path := p.wish(t, `{"title":"Camera"}`)
	const requests = 8
	results := make([]*httptest.ResponseRecorder, requests)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range requests {
		group.Go(func() {
			<-start
			results[i] = p.request(t, http.MethodPost, path+"/promote", promotion(p.area, ""))
		})
	}
	close(start)
	group.Wait()
	created := 0
	for _, rec := range results {
		switch rec.Code {
		case 200:
			created++
		case 409:
			if code := decode[map[string]string](t, rec)["error"]; code != "already_promoted" {
				t.Fatalf("error = %q", code)
			}
		default:
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
		}
	}
	if created != 1 || p.goalCount(t) != 1 {
		t.Fatalf("%d requests succeeded and made %d goals, want 1", created, p.goalCount(t))
	}
}

// A request that relies on what it read must wait for a change that is under way.
func TestRequestsWaitForTheUsersLock(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		// prepare returns the change that is under way and the request to send.
		prepare func(*testing.T, *person) (change, method, path, body string)
	}{
		{"fulfil a reward while its goal is reopened", "reward_locked", func(t *testing.T, p *person) (string, string, string, string) {
			goal := p.addGoal(t, "Goal")
			p.setGoal(t, goal, `{"status":"completed"}`)
			path := p.wish(t, `{"title":"Watch","rewardGoalId":"`+goal+`"}`)
			return "UPDATE goals SET status = 'active', completed_at = NULL", http.MethodPatch, path, `{"fulfilled":true}`
		}},
		{"reorder while an item is added", "order_outdated", func(t *testing.T, p *person) (string, string, string, string) {
			id := p.envision(t, `{"title":"A"}`)
			return "INSERT INTO vision_items (user_id, title, position) SELECT user_id, 'B', 2 FROM vision_items",
				http.MethodPut, visionPath + "/order", order(id)
		}},
		{"promote while the wish becomes a goal", "already_promoted", func(t *testing.T, p *person) (string, string, string, string) {
			p.addGoal(t, "Goal")
			path := p.wish(t, `{"title":"Camera"}`)
			return "UPDATE wishlist_items SET promoted_goal_id = (SELECT id FROM goals)",
				http.MethodPost, path + "/promote", promotion(p.area, "")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t)
			p := a.signIn(t, "owner")
			change, method, path, body := tc.prepare(t, p)
			tx, err := a.db.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
			var pid int
			err = tx.QueryRow(t.Context(), `SELECT pg_backend_pid()
				FROM (SELECT pg_advisory_xact_lock(hashtextextended('areas:' || id::text, 0)) FROM users) AS locked`).Scan(&pid)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(t.Context(), change); err != nil {
				t.Fatal(err)
			}
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- p.request(t, method, path, body) }()
			for deadline := time.Now().Add(20 * time.Second); ; {
				var waiting bool
				if err := a.db.QueryRow(t.Context(), `SELECT EXISTS (
					SELECT 1 FROM pg_stat_activity WHERE $1 = ANY (pg_blocking_pids(pid)))`, pid).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				select {
				case rec := <-done:
					t.Fatalf("the request did not wait: status = %d, body = %s", rec.Code, rec.Body)
				case <-time.After(5 * time.Millisecond):
				}
				if time.Now().After(deadline) {
					t.Fatal("the request neither waited nor finished")
				}
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			rec := <-done
			if rec.Code != http.StatusConflict || decode[map[string]string](t, rec)["error"] != tc.code {
				t.Fatalf("status = %d, body = %s, want 409 %s", rec.Code, rec.Body, tc.code)
			}
		})
	}
}

func TestRefusedPromotionMakesNoGoal(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	path := p.wish(t, `{"title":"Camera"}`)
	refuse := func(body string, status int, code string) {
		t.Helper()
		p.refuse(t, http.MethodPost, path+"/promote", body, status, code)
	}
	refuse(promotion(other.area, ""), 404, "not_found")
	refuse(promotion(missingID, ""), 404, "not_found")
	refuse(promotion("nope", ""), 422, "invalid_area_id")
	refuse(`{}`, 422, "invalid_area_id")
	refuse(`{"areaId":"`+p.area+`","endDate":"2027-12-31","progressType":"manual"}`, 422, "invalid_date")
	refuse(`{"areaId":"`+p.area+`","startDate":"2027-12-31","endDate":"2027-01-01","progressType":"manual"}`, 422, "invalid_date_range")
	refuse(`{"areaId":"`+p.area+`","startDate":"2027-01-01","endDate":"2027-12-31","progressType":"target"}`, 422, "invalid_target_value")
	refuse(promotion(p.area, `,"targetValue":0`), 422, "invalid_target_value")
	refuse(promotion(p.area, `,"title":""`), 422, "invalid_title")
	refuse(promotion(p.area, `,"goalId":"x"`), 400, "invalid_json")

	p.editWish(t, path, `{"archived":true}`)
	refuse(promotion(p.area, ""), 409, "item_archived")
	p.editWish(t, path, `{"archived":false,"fulfilled":true}`)
	refuse(promotion(p.area, ""), 409, "item_fulfilled")
	p.editWish(t, path, `{"fulfilled":false}`)
	second := p.create(t, "/api/areas", `{"name":"Second","color":"blue","icon":"circle"}`)
	p.patch(t, "/api/areas/"+second, `{"archived":true}`)
	refuse(promotion(second, ""), 409, "area_archived")

	if _, err := a.db.Exec(t.Context(), `ALTER TABLE wishlist_items ADD CONSTRAINT refuse CHECK (promoted_goal_id IS NULL)`); err != nil {
		t.Fatal(err)
	}
	refuse(promotion(p.area, ""), 500, "internal")
	if n := p.goalCount(t); n != 0 {
		t.Fatalf("refused promotions left %d goals", n)
	}
}
