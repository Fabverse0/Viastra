package inbox

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// The other tests use a fake task creator. This one proves that the tasks
// module accepts the longest title and content an item can have.
func TestProcessCreatesRealTask(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	taskService := tasks.NewService(a.db, areas.NewService(a.db, goals.HasOpenGoals), time.Now)
	a.service.creators[TypeTask] = taskService.CreateInTx

	content := strings.Repeat("😀", maxContentRunes-2) + "\na"
	title := strings.Repeat("猫", maxTitleRunes)
	item := a.create(t, token, content)
	done := a.process(t, token, item, `{"type":"task","title":"`+title+`"}`)

	var taskID pgtype.UUID
	var gotTitle, gotNotes string
	err := a.db.QueryRow(t.Context(), "SELECT id, title, notes FROM tasks").Scan(&taskID, &gotTitle, &gotNotes)
	if err != nil {
		t.Fatal(err)
	}
	if taskID != done.ResultID || gotTitle != title || gotNotes != content {
		t.Fatalf("stored task %v does not match item %+v", taskID, done)
	}
	wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), `{"type":"task","title":"Lagi"}`), 409, "already_processed")
}
