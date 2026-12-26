package gate

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const (
	notePartChars = 8000
	// A page has at most 8 times two texts, 40000 characters. Above 50000, Claude Code
	// puts an answer into a file on the computer of the user.
	textChars      = 2500
	textsPerPage   = 8
	maxSearchSkip  = 200
	completedItems = 20
)

var (
	// ErrInvalidCursor is returned for a cursor that no page gave out.
	ErrInvalidCursor = errors.New("invalid cursor")
	// ErrInvalidQuery is returned for text that cannot be searched for.
	ErrInvalidQuery = fulltext.ErrInvalidQuery
	// ErrNotFound is returned for an item that is closed, belongs to someone else or
	// does not exist. Nothing may tell these apart.
	ErrNotFound = errors.New("not found")
)

// A NoteMatch is a note that was found.
type NoteMatch struct {
	ID        pgtype.UUID `json:"id"`
	Title     string      `json:"title"`
	Snippet   string      `json:"snippet"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// SearchNotes returns the best matches and the cursor of the next page, or an empty one.
func (v *View) SearchNotes(ctx context.Context, text, cursor string, limit int) ([]NoteMatch, string, error) {
	query, err := fulltext.Parse(ctx, v.tx, text)
	if err != nil {
		return nil, "", err
	}
	skip, err := decodeNumber(cursor, maxSearchSkip)
	if err != nil {
		return nil, "", err
	}
	found := []NoteMatch{}
	if query == "" {
		return found, "", nil
	}
	rows, err := notes.SearchAmong(ctx, v.tx, v.grant.UserID, v.ids(links.TypeNote), query, int32(skip), int32(limit+1)) //nolint:gosec // Both are small.
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		if skip+limit <= maxSearchSkip {
			next = encodeCursor(strconv.Itoa(skip + limit))
		}
	}
	for _, row := range rows {
		found = append(found, NoteMatch(row))
	}
	return found, next, nil
}

// A NotePart is a piece of a note.
type NotePart struct {
	ID        pgtype.UUID `json:"id"`
	Title     string      `json:"title"`
	Text      string      `json:"text"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// ReadNote returns a piece of a note and the cursor of the next one, or an empty one.
func (v *View) ReadNote(ctx context.Context, id pgtype.UUID, cursor string) (NotePart, string, error) {
	if !v.visible[links.TypeNote][id] {
		return NotePart{}, "", ErrNotFound
	}
	const maxNoteChars = 200 * 1024 // The body has at most this many bytes.
	skip, err := decodeNumber(cursor, maxNoteChars)
	if err != nil {
		return NotePart{}, "", err
	}
	part, ok, err := notes.ReadPart(ctx, v.tx, v.grant.UserID, id, int32(skip), notePartChars) //nolint:gosec // At most maxNoteChars.
	if err != nil {
		return NotePart{}, "", err
	}
	if !ok {
		return NotePart{}, "", ErrNotFound
	}
	next := ""
	if skip+notePartChars < part.Length {
		next = encodeCursor(strconv.Itoa(skip + notePartChars))
	}
	return NotePart{ID: part.ID, Title: part.Title, Text: part.Text, UpdatedAt: part.UpdatedAt}, next, nil
}

// A Goal is a goal with its progress. It has no description, because the links in one
// are not known.
type Goal struct {
	ID           pgtype.UUID    `json:"id"`
	Title        string         `json:"title"`
	Area         string         `json:"area"`
	Status       string         `json:"status"`
	StartDate    string         `json:"start_date"`
	EndDate      string         `json:"end_date"`
	Progress     *int           `json:"progress_percent"` // Null while there is nothing to compute it from.
	CurrentValue pgtype.Numeric `json:"current_value"`
	TargetValue  pgtype.Numeric `json:"target_value"`
	Unit         string         `json:"unit"`
}

// A Milestone is a step of a goal.
type Milestone struct {
	ID        pgtype.UUID `json:"id"`
	Title     string      `json:"title"`
	DueDate   *string     `json:"due_date"`
	Progress  int         `json:"progress_percent"`
	Completed bool        `json:"completed"`
}

// ListGoals returns unarchived goals, the newest first, and the cursor of the next page
// or an empty one. An empty status means any.
func (v *View) ListGoals(ctx context.Context, status, cursor string, limit int) ([]Goal, string, error) {
	var before pgtype.UUID
	if cursor != "" {
		raw, ok := decodeCursor(cursor)
		if before, ok = parseID(raw, ok); !ok {
			return nil, "", ErrInvalidCursor
		}
	}
	rows, err := v.goals.ListAmong(ctx, v.tx, v.grant.UserID, goals.AmongQuery{
		IDs: v.ids(links.TypeGoal), Status: status, Before: before, Limit: int32(limit) + 1, //nolint:gosec // The caller bounds it.
	})
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > limit {
		rows = rows[:limit]
		next = encodeCursor(rows[limit-1].ID.String())
	}
	list := make([]Goal, 0, len(rows))
	for _, row := range rows {
		list = append(list, v.goal(row))
	}
	return list, next, nil
}

// ReadGoal returns an unarchived goal with its unarchived milestones.
func (v *View) ReadGoal(ctx context.Context, id pgtype.UUID) (Goal, []Milestone, error) {
	if !v.visible[links.TypeGoal][id] {
		return Goal{}, nil, ErrNotFound
	}
	rows, err := v.goals.ListAmong(ctx, v.tx, v.grant.UserID, goals.AmongQuery{IDs: []pgtype.UUID{id}, Limit: 1})
	if err != nil {
		return Goal{}, nil, err
	}
	if len(rows) == 0 {
		return Goal{}, nil, ErrNotFound
	}
	stored, err := v.goals.Milestones(ctx, v.tx, v.grant.UserID, id)
	if err != nil {
		return Goal{}, nil, err
	}
	milestones := make([]Milestone, 0, len(stored))
	for _, row := range stored {
		if row.ArchivedAt == nil && v.visible[links.TypeMilestone][row.ID] {
			milestones = append(milestones, Milestone{
				ID: row.ID, Title: row.Title, DueDate: row.DueDate, Progress: row.Progress, Completed: row.CompletedAt != nil,
			})
		}
	}
	return v.goal(rows[0]), milestones, nil
}

func (v *View) goal(row goals.Goal) Goal {
	return Goal{
		ID: row.ID, Title: row.Title, Area: v.areas[row.AreaID], Status: row.Status, StartDate: row.StartDate, EndDate: row.EndDate,
		Progress: row.Progress, CurrentValue: row.CurrentValue, TargetValue: row.TargetValue, Unit: row.Unit,
	}
}

// eventKinds lists the events that can be seen, with the kind that opens each. An event
// that is not here stays closed.
var eventKinds = map[timeline.EventType]struct{ kind, linkType string }{
	timeline.TaskCompleted:      {Tasks, links.TypeTask},
	timeline.MilestoneCompleted: {Goals, links.TypeMilestone},
	timeline.GoalCompleted:      {Goals, links.TypeGoal},
	timeline.NoteCreated:        {Notes, links.TypeNote},
	timeline.AchievementCreated: {Achievements, links.TypeAchievement},
	timeline.MoodRecorded:       {Mood, ""},
}

// events asks for those of the given types that are open, or for all open ones.
func (v *View) events(from, to time.Time, types ...timeline.EventType) timeline.AmongQuery {
	start, _ := day.Range(from, v.loc)
	_, until := day.Range(to, v.loc)
	query := timeline.AmongQuery{From: start, Until: until}
	for event, about := range eventKinds {
		if !v.grant.Opens(about.kind) || (len(types) > 0 && !slices.Contains(types, event)) {
			continue
		}
		items := v.visible[about.linkType]
		if event == timeline.MoodRecorded {
			items = v.moodLogs
		}
		query.Types = append(query.Types, event)
		for id := range items {
			query.EntityIDs = append(query.EntityIDs, id)
		}
	}
	return query
}

func (v *View) eventTitle(row timeline.SeenEvent) string {
	kind := eventKinds[row.Type].linkType
	if !v.visible[kind][row.EntityID] {
		return ""
	}
	return v.titles[links.End{Type: kind, ID: row.EntityID}]
}

// An Event is something that happened.
type Event struct {
	Type       string      `json:"type"`
	OccurredAt time.Time   `json:"occurred_at"`
	Day        string      `json:"day"`
	ItemID     pgtype.UUID `json:"item_id"`
	ItemDate   *string     `json:"item_date"` // The day that a mood, an achievement or one of a recurring task is about.
	Title      string      `json:"title,omitempty"`
	Mood       *int16      `json:"mood,omitempty"`
}

// Events returns what happened from from to to, both included, the newest first, and the
// cursor of the next page or an empty one.
func (v *View) Events(ctx context.Context, from, to time.Time, cursor string, limit int) ([]Event, string, error) {
	list := []Event{}
	if !v.grant.Opens(Timeline) {
		return list, "", nil
	}
	query := v.events(from, to)
	query.Cursor, query.Limit = cursor, limit
	rows, next, err := timeline.ListAmong(ctx, v.tx, v.grant.UserID, query)
	if errors.Is(err, timeline.ErrInvalidCursor) {
		return nil, "", ErrInvalidCursor
	}
	if err != nil {
		return nil, "", err
	}
	for _, row := range rows {
		event := Event{
			Type: string(row.Type), OccurredAt: row.OccurredAt, Day: day.Of(row.OccurredAt, v.loc).Format(time.DateOnly),
			ItemID: row.EntityID, Title: v.eventTitle(row), Mood: row.Mood,
		}
		if row.EntityDate.Valid {
			date := row.EntityDate.Time.Format(time.DateOnly)
			event.ItemDate = &date
		}
		list = append(list, event)
	}
	return list, next, nil
}

// Today returns the current day of the user.
func (v *View) Today(now time.Time) time.Time { return day.Of(now, v.loc) }

// Done is what was completed in a period. Items holds only the latest ones.
type Done struct {
	Count int64      `json:"count"`
	Items []DoneItem `json:"items"`
}

// A DoneItem is one of them.
type DoneItem struct {
	ID    pgtype.UUID `json:"id"`
	Title string      `json:"title"`
	Day   string      `json:"day"`
}

// A MoodDay is the mood of one day, from 1 to 5.
type MoodDay struct {
	Day  string   `json:"day"`
	Mood int16    `json:"mood"`
	Tags []string `json:"tags"`
}

// Numbers tells what happened in a period. A field is null while its kind is closed.
type Numbers struct {
	TasksCompleted      *int64    `json:"tasks_completed,omitempty"`
	GoalsCompleted      *Done     `json:"goals_completed,omitempty"`
	MilestonesCompleted *Done     `json:"milestones_completed,omitempty"`
	Achievements        *Done     `json:"achievements,omitempty"`
	NotesCreated        *int64    `json:"notes_created,omitempty"`
	Moods               []MoodDay `json:"moods,omitzero"`
}

// Summarize covers the days from from to to, both included.
func (v *View) Summarize(ctx context.Context, from, to time.Time) (Numbers, error) {
	var numbers Numbers
	user := v.grant.UserID
	counts, err := timeline.CountAmong(ctx, v.tx, user, v.events(from, to))
	if err != nil {
		return numbers, err
	}
	if v.grant.Opens(Tasks) {
		numbers.TasksCompleted = new(counts[timeline.TaskCompleted])
	}
	if v.grant.Opens(Notes) {
		numbers.NotesCreated = new(counts[timeline.NoteCreated])
	}
	if v.grant.Opens(Goals) {
		for event, field := range map[timeline.EventType]**Done{
			timeline.GoalCompleted: &numbers.GoalsCompleted, timeline.MilestoneCompleted: &numbers.MilestonesCompleted,
		} {
			query := v.events(from, to, event)
			query.Limit = completedItems
			rows, _, err := timeline.ListAmong(ctx, v.tx, user, query)
			if err != nil {
				return numbers, err
			}
			done := &Done{Count: counts[event], Items: []DoneItem{}}
			for _, row := range rows {
				done.Items = append(done.Items, DoneItem{ID: row.EntityID, Title: v.eventTitle(row), Day: day.Of(row.OccurredAt, v.loc).Format(time.DateOnly)})
			}
			*field = done
		}
	}
	if v.grant.Opens(Achievements) {
		found, err := achievements.SummarizeAmong(ctx, v.tx, user, v.ids(links.TypeAchievement), from, to)
		if err != nil {
			return numbers, err
		}
		numbers.Achievements = &Done{Count: found.Count, Items: []DoneItem{}}
		for _, item := range found.Items {
			numbers.Achievements.Items = append(numbers.Achievements.Items, DoneItem{ID: item.ID, Title: item.Title, Day: item.Date})
		}
	}
	if v.grant.Opens(Mood) {
		moods, err := dailylog.Moods(ctx, v.tx, user, from, to)
		if err != nil {
			return numbers, err
		}
		numbers.Moods = make([]MoodDay, 0, len(moods))
		for _, mood := range moods {
			numbers.Moods = append(numbers.Moods, MoodDay{Day: mood.Date.Format(time.DateOnly), Mood: mood.Mood, Tags: slices.DeleteFunc(mood.Tags, func(tag string) bool { return tag != v.openText(tag) })})
		}
	}
	return numbers, nil
}

// A Text is what the user wrote about a day or a period.
type Text struct {
	Type      string `json:"type"` // daily_log, weekly_review, monthly_review or yearly_review.
	Day       string `json:"day"`  // Or the first day of the period.
	Text      string `json:"text"`
	Gratitude string `json:"gratitude,omitempty"`
	NextFocus string `json:"next_focus,omitempty"`
	Truncated bool   `json:"truncated"`
}

func (t Text) position() string { return t.Day + " " + t.Type }

// Texts returns the daily logs and the reviews of a period, the oldest first, and the
// cursor of the next page or an empty one. A review belongs to the day its period starts.
func (v *View) Texts(ctx context.Context, from, to time.Time, cursor string) ([]Text, string, error) {
	after := ""
	if cursor != "" {
		var ok bool
		after, ok = decodeCursor(cursor)
		rawDay, _, _ := strings.Cut(after, " ")
		start, err := time.Parse(time.DateOnly, rawDay)
		if !ok || err != nil {
			return nil, "", ErrInvalidCursor
		}
		if start.After(from) {
			from = start
		}
	}
	// The day of the cursor is read again. It has at most one log and three reviews.
	const limit = textsPerPage + 1 + 4
	logs, err := dailylog.TextsAmong(ctx, v.tx, v.grant.UserID, v.ids(links.TypeDailyLog), from, to, textChars, limit)
	if err != nil {
		return nil, "", err
	}
	written, err := reviews.TextsAmong(ctx, v.tx, v.grant.UserID, v.ids(links.TypeReview), from, to, textChars, limit)
	if err != nil {
		return nil, "", err
	}
	texts := make([]Text, 0, len(logs)+len(written))
	for _, log := range logs {
		texts = append(texts, Text{
			Type: DailyLog, Day: log.Date.Format(time.DateOnly), Text: log.Note, Gratitude: log.Gratitude, Truncated: log.Truncated,
		})
	}
	for _, review := range written {
		texts = append(texts, Text{
			Type: review.Kind + "_review", Day: review.PeriodStart.Format(time.DateOnly), Text: review.Content,
			NextFocus: review.NextFocus, Truncated: review.Truncated,
		})
	}
	texts = slices.DeleteFunc(texts, func(text Text) bool { return text.position() <= after })
	slices.SortFunc(texts, func(a, b Text) int { return strings.Compare(a.position(), b.position()) })
	if len(texts) <= textsPerPage {
		return texts, "", nil
	}
	texts = texts[:textsPerPage]
	return texts, encodeCursor(texts[textsPerPage-1].position()), nil
}

// Cursors hold nothing that the page before did not show.
func encodeCursor(position string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(position))
}

func decodeCursor(cursor string) (string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	return string(raw), err == nil
}

func decodeNumber(cursor string, limit int) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, ok := decodeCursor(cursor)
	number, err := strconv.Atoi(raw)
	if !ok || err != nil || number < 0 || number > limit {
		return 0, ErrInvalidCursor
	}
	return number, nil
}

func parseID(raw string, ok bool) (pgtype.UUID, bool) {
	id, valid := request.ParseID(raw)
	return id, ok && valid
}
