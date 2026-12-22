package goals

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

type goalEntry struct {
	ID         pgtype.UUID    `json:"id"`
	GoalID     pgtype.UUID    `json:"goalId"`
	Value      pgtype.Numeric `json:"value"`
	Note       string         `json:"note"`
	Date       string         `json:"date"`
	CreatedAt  time.Time      `json:"createdAt"`
	UpdatedAt  time.Time      `json:"updatedAt"`
	ArchivedAt *time.Time     `json:"archivedAt"`
}

type entryPage struct {
	Entries    []goalEntry `json:"entries"`
	NextCursor *string     `json:"nextCursor"`
}

func entryFromRow(row goalsdb.GoalProgressEntry) goalEntry {
	return goalEntry{
		ID: row.ID, GoalID: row.GoalID, Value: row.Value, Note: row.Note,
		Date: row.EntryDate.Time.Format(time.DateOnly), CreatedAt: row.CreatedAt.Time.UTC(),
		UpdatedAt: row.UpdatedAt.Time.UTC(), ArchivedAt: timestamp(row.ArchivedAt),
	}
}

func (s *Service) listEntries(ctx context.Context, params goalsdb.ListEntriesParams) (entryPage, error) {
	var page entryPage
	err := s.readSnapshot(ctx, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		if _, err := getGoal(ctx, q, params.UserID, params.GoalID); err != nil {
			return err
		}
		rows, err := q.ListEntries(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) == int(params.MaxRows) {
			rows = rows[:len(rows)-1]
			last := rows[len(rows)-1]
			next := base64.RawURLEncoding.EncodeToString([]byte(last.EntryDate.Time.Format(time.DateOnly) + " " + last.ID.String()))
			page.NextCursor = &next
		}
		page.Entries = make([]goalEntry, 0, len(rows))
		for _, row := range rows {
			page.Entries = append(page.Entries, entryFromRow(row))
		}
		return nil
	})
	return page, err
}

func (s *Service) createEntry(ctx context.Context, user auth.User, goalID pgtype.UUID, input entryFields) (goalEntry, error) {
	var entry goalEntry
	err := s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		goal, err := getGoal(ctx, q, user.ID, goalID)
		if err != nil {
			return err
		}
		if goal.ProgressType != "target" || goal.ArchivedAt.Valid || !openStatus(goal.Status) {
			return errGoalNotLoggable
		}
		today, err := s.entryToday(user)
		if err != nil {
			return err
		}
		fields, err := input.parse(today)
		if err != nil {
			return err
		}
		if !fields.Value.Valid {
			return errInvalidEntryValue
		}
		if !fields.EntryDate.Valid {
			fields.EntryDate = pgtype.Date{Time: today, Valid: true}
		}
		row, err := q.CreateEntry(ctx, goalsdb.CreateEntryParams{
			UserID: user.ID, GoalID: goalID, Value: fields.Value, Note: fields.Note.String, EntryDate: fields.EntryDate,
		})
		if err == nil {
			entry = entryFromRow(row)
		}
		return err
	})
	return entry, err
}

func (s *Service) patchEntry(ctx context.Context, user auth.User, id pgtype.UUID, input entryPatch) (goalEntry, error) {
	var entry goalEntry
	err := s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		row, err := q.GetEntry(ctx, goalsdb.GetEntryParams{UserID: user.ID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		if input.Value.Set || input.Note.Set || input.Date.Set || input.Archived.Set {
			var today time.Time
			if input.Date.Set {
				today, err = s.entryToday(user)
				if err != nil {
					return err
				}
			}
			params, err := input.parse(today)
			if err != nil {
				return err
			}
			params.UserID, params.ID = user.ID, id
			params.Archived = pgtype.Bool{Bool: input.Archived.Value, Valid: input.Archived.Set}
			row, err = q.UpdateEntry(ctx, params)
			if err != nil {
				return err
			}
		}
		entry = entryFromRow(row)
		return nil
	})
	return entry, err
}

func (s *Service) entryToday(user auth.User) (time.Time, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("load time zone: %w", err)
	}
	return day.Of(s.now(), loc), nil
}
