package goals

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAreaArchiveRules(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	areaID := a.createArea(t, token, "Health")
	otherID := a.createArea(t, token, "Other")
	goal := a.createGoal(t, token, areaID, "auto")
	path := goalsPath + "/" + goal.ID.String()
	areaPath := areasPath + areaID
	const archive = `{"archived":true}`
	const restore = `{"archived":false}`

	wantResponse(t, a.request(t, token, http.MethodPatch, areaPath, archive), 409, "area_has_open_goals")
	a.patchGoal(t, token, path, `{"status":"paused"}`)
	wantResponse(t, a.request(t, token, http.MethodPatch, areaPath, archive), 409, "area_has_open_goals")
	a.patchGoal(t, token, path, `{"status":"completed"}`)
	wantResponse(t, a.request(t, token, http.MethodPatch, areaPath, archive), 200, "")

	wantResponse(t, a.request(t, token, http.MethodPost, goalsPath, goalBody(areaID, "auto")), 409, "area_archived")
	for _, status := range []string{"active", "paused"} {
		wantResponse(t, a.request(t, token, http.MethodPatch, path, fmt.Sprintf(`{"status":%q}`, status)), 409, "area_archived")
	}
	a.patchGoal(t, token, path, archive)
	wantResponse(t, a.request(t, token, http.MethodPatch, path, restore), 409, "area_archived")
	otherGoal := a.createGoal(t, token, otherID, "auto")
	otherPath := goalsPath + "/" + otherGoal.ID.String()
	wantResponse(t, a.request(t, token, http.MethodPatch, otherPath, fmt.Sprintf(`{"areaId":%q}`, areaID)), 409, "area_archived")

	moved := a.patchGoal(t, token, path, fmt.Sprintf(`{"areaId":%q,"archived":false,"status":"active"}`, otherID))
	if moved.AreaID.String() != otherID || moved.Status != "active" || moved.ArchivedAt != nil || moved.CompletedAt != nil {
		t.Fatalf("combined move, restore and reopen = %+v", moved)
	}
	a.patchGoal(t, token, path, archive)
	a.patchGoal(t, token, otherPath, `{"status":"cancelled"}`)
	wantResponse(t, a.request(t, token, http.MethodPatch, areasPath+otherID, archive), 200, "")
	wantResponse(t, a.request(t, token, http.MethodPatch, path, restore), 409, "area_archived")
	wantResponse(t, a.request(t, token, http.MethodPatch, areasPath+otherID, restore), 200, "")
	a.patchGoal(t, token, path, restore)
}

func TestConcurrentAreaArchiveAndGoalChanges(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	sourceID := a.createArea(t, token, "Source")
	for _, change := range []string{"create", "move", "reopen", "restore"} {
		t.Run(change, func(t *testing.T) {
			areaID := a.createArea(t, token, change)
			method, path, body, success := http.MethodPost, goalsPath, goalBody(areaID, "auto"), 201
			if change != "create" {
				method, success = http.MethodPatch, 200
				goalArea := areaID
				if change == "move" {
					goalArea = sourceID
				}
				goal := a.createGoal(t, token, goalArea, "auto")
				path = goalsPath + "/" + goal.ID.String()
				switch change {
				case "move":
					body = fmt.Sprintf(`{"areaId":%q}`, areaID)
				case "reopen":
					a.patchGoal(t, token, path, `{"status":"completed"}`)
					body = `{"status":"paused"}`
				case "restore":
					a.patchGoal(t, token, path, `{"archived":true}`)
					body = `{"archived":false}`
				}
			}

			start := make(chan struct{})
			changed := make(chan *httptest.ResponseRecorder, 1)
			archived := make(chan *httptest.ResponseRecorder, 1)
			go func() {
				<-start
				changed <- a.request(t, token, method, path, body)
			}()
			go func() {
				<-start
				archived <- a.request(t, token, http.MethodPatch, areasPath+areaID, `{"archived":true}`)
			}()
			close(start)
			goalResult, areaResult := <-changed, <-archived
			if goalResult.Code == success {
				wantResponse(t, areaResult, 409, "area_has_open_goals")
				wantResponse(t, a.request(t, token, http.MethodPatch, areasPath+areaID, `{"archived":true}`), 409, "area_has_open_goals")
				return
			}
			wantResponse(t, goalResult, 409, "area_archived")
			wantResponse(t, areaResult, 200, "")
			wantResponse(t, a.request(t, token, method, path, body), 409, "area_archived")
		})
	}
}
