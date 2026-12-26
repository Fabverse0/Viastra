package dailylog

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
)

// TextFields returns the parts that can hold references in MCP results, including archived items.
func TextFields(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (map[pgtype.UUID][]string, error) {
	rows, err := dailylogdb.New(tx).ListLogTextFields(ctx, userID)
	texts := make(map[pgtype.UUID][]string, len(rows))
	for _, row := range rows {
		texts[row.ID] = []string{row.Note, row.Gratitude}
	}
	return texts, err
}

// A Text is what the user wrote on one day, without the mood.
type Text struct {
	ID        pgtype.UUID
	Date      time.Time
	Note      string
	Gratitude string
	Truncated bool
}

// TextsAmong returns the logs in ids that have a text, the oldest first. Each text is
// cut off after maxChars characters.
func TextsAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID, from, to time.Time, maxChars, limit int32) ([]Text, error) {
	rows, err := dailylogdb.New(tx).ListLogTextsAmong(ctx, dailylogdb.ListLogTextsAmongParams{
		UserID: userID, Ids: ids, FromDate: pgDate(from), ToDate: pgDate(to), MaxChars: maxChars, MaxRows: limit,
	})
	texts := make([]Text, 0, len(rows))
	for _, row := range rows {
		texts = append(texts, Text{ID: row.ID, Date: row.LogDate.Time, Note: row.Note, Gratitude: row.Gratitude, Truncated: row.Truncated})
	}
	return texts, err
}

// A Mood is the mood of one day.
type Mood struct {
	Date time.Time
	Mood int16
	Tags []string
}

// Moods returns the recorded moods of a period, the oldest first.
func Moods(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, from, to time.Time) ([]Mood, error) {
	rows, err := dailylogdb.New(tx).ListMoods(ctx, dailylogdb.ListMoodsParams{UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to)})
	moods := make([]Mood, 0, len(rows))
	for _, row := range rows {
		moods = append(moods, Mood{Date: row.LogDate.Time, Mood: row.Mood, Tags: row.MoodTags})
	}
	return moods, err
}
