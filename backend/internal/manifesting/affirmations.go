package manifesting

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
)

type Affirmation struct {
	ID         pgtype.UUID `json:"id"`
	Content    string      `json:"content"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
	ArchivedAt *time.Time  `json:"archivedAt"`
}

// A DailyAffirmation has no affirmation while the user has none.
type DailyAffirmation struct {
	Date        string       `json:"date"`
	Affirmation *Affirmation `json:"affirmation"`
}

func affirmationFromRow(row manifestingdb.Affirmation) Affirmation {
	return Affirmation{
		ID: row.ID, Content: row.Content, CreatedAt: row.CreatedAt.Time.UTC(),
		UpdatedAt: row.UpdatedAt.Time.UTC(), ArchivedAt: optionalTime(row.ArchivedAt),
	}
}

func (s *Service) todaysAffirmation(ctx context.Context, user auth.User) (DailyAffirmation, error) {
	date, start, err := s.today(user)
	if err != nil {
		return DailyAffirmation{}, err
	}
	rows, err := s.queries.ListRotation(ctx, manifestingdb.ListRotationParams{UserID: user.ID, DayStart: pgTime(start)})
	if err != nil {
		return DailyAffirmation{}, err
	}
	daily := DailyAffirmation{Date: date.Format(time.DateOnly)}
	if row, ok := pickAffirmation(rows, date, start); ok {
		affirmation := affirmationFromRow(row)
		daily.Affirmation = &affirmation
	}
	return daily, nil
}

// pickAffirmation gives each affirmation its turn by the number of the day, so
// nothing has to be stored. Only those from before today take part, archived today
// or not: adding, archiving or restoring another one keeps today's choice. rows are
// ordered by ID, and date is the user's day, which began at start.
func pickAffirmation(rows []manifestingdb.Affirmation, date, start time.Time) (manifestingdb.Affirmation, bool) {
	var rotation, added []manifestingdb.Affirmation
	for _, row := range rows {
		if row.ActiveSince.Time.Before(start) {
			rotation = append(rotation, row)
		} else if !row.ArchivedAt.Valid {
			added = append(added, row)
		}
	}
	dayNumber := int(date.Unix() / (24 * 60 * 60))
	for i := range rotation {
		// The next one takes over when the choice itself was archived today.
		row := rotation[(dayNumber+i)%len(rotation)]
		if !row.ArchivedAt.Valid {
			return row, true
		}
	}
	if len(added) == 0 {
		return manifestingdb.Affirmation{}, false
	}
	// The first day has no rotation yet, and the oldest does not change by adding more.
	return slices.MinFunc(added, func(a, b manifestingdb.Affirmation) int {
		return a.ActiveSince.Time.Compare(b.ActiveSince.Time)
	}), true
}

func (s *Service) listAffirmations(ctx context.Context, userID pgtype.UUID, archived bool) ([]Affirmation, error) {
	rows, err := s.queries.ListAffirmations(ctx, manifestingdb.ListAffirmationsParams{UserID: userID, Archived: archived})
	affirmations := make([]Affirmation, 0, len(rows))
	for _, row := range rows {
		affirmations = append(affirmations, affirmationFromRow(row))
	}
	return affirmations, err
}

func (s *Service) getAffirmation(ctx context.Context, userID, id pgtype.UUID) (Affirmation, error) {
	row, err := s.queries.GetAffirmation(ctx, manifestingdb.GetAffirmationParams{UserID: userID, ID: id})
	return affirmationFromRow(row), notFound(err)
}

func (s *Service) createAffirmation(ctx context.Context, userID pgtype.UUID, input affirmationInput) (Affirmation, error) {
	content, err := cleanContent(input.Content.Value)
	if err != nil {
		return Affirmation{}, err
	}
	row, err := s.queries.CreateAffirmation(ctx, manifestingdb.CreateAffirmationParams{
		UserID: userID, Content: content, Now: pgTime(s.now()),
	})
	return affirmationFromRow(row), err
}

func (s *Service) patchAffirmation(ctx context.Context, user auth.User, id pgtype.UUID, input affirmationPatch) (Affirmation, error) {
	if !input.Content.Set && !input.Archived.Set {
		return s.getAffirmation(ctx, user.ID, id)
	}
	_, start, err := s.today(user)
	if err != nil {
		return Affirmation{}, err
	}
	params := manifestingdb.UpdateAffirmationParams{
		UserID: user.ID, ID: id, Archived: optionalBool(input.Archived), Now: pgTime(s.now()), DayStart: pgTime(start),
	}
	if input.Content.Set {
		content, err := cleanContent(input.Content.Value)
		if err != nil {
			return Affirmation{}, err
		}
		params.Content = pgtype.Text{String: content, Valid: true}
	}
	row, err := s.queries.UpdateAffirmation(ctx, params)
	return affirmationFromRow(row), notFound(err)
}
