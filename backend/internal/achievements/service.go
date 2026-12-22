// Package achievements keeps what each person has achieved, whether it follows
// from a completed goal or was added by hand.
package achievements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type Achievement struct {
	ID          pgtype.UUID `json:"id"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Date        string      `json:"date"`
	AreaID      pgtype.UUID `json:"areaId"`
	Source      string      `json:"source"`
	// The origin of an automatic achievement. Only one from a milestone has both.
	GoalID           pgtype.UUID     `json:"goalId"`
	MilestoneID      pgtype.UUID     `json:"milestoneId"`
	Evidence         json.RawMessage `json:"evidence"`
	InCV             bool            `json:"inCv"`
	InPortfolio      bool            `json:"inPortfolio"`
	LinkedInPostedOn pgtype.Date     `json:"linkedinPostedOn"`
	CreatedAt        time.Time       `json:"createdAt"`
	UpdatedAt        time.Time       `json:"updatedAt"`
	ArchivedAt       *time.Time      `json:"archivedAt"`
}

type Page struct {
	Achievements []Achievement `json:"achievements"`
	NextCursor   *string       `json:"nextCursor"`
}

type areaService interface {
	WithLock(context.Context, pgtype.UUID, func(pgx.Tx) error) error
	RequireActive(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) error
}

type Service struct {
	queries *achievementsdb.Queries
	areas   areaService
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool, areas areaService, now func() time.Time) *Service {
	return &Service{queries: achievementsdb.New(pool), areas: areas, now: now}
}

// Sync makes the automatic achievement of a goal or milestone match its current
// state. The goals module calls it in the transaction that changes the origin.
func Sync(ctx context.Context, tx pgx.Tx, user auth.User, origin goals.AchievementOrigin) error {
	q := achievementsdb.New(tx)
	if !origin.AchievedAt.Valid {
		return q.WithdrawAchievement(ctx, achievementsdb.WithdrawAchievementParams{
			UserID: user.ID, GoalID: origin.GoalID, MilestoneID: origin.MilestoneID,
		})
	}
	date, err := userDay(user, origin.AchievedAt.Time)
	if err != nil {
		return err
	}
	return q.RecordAchievement(ctx, achievementsdb.RecordAchievementParams{
		UserID: user.ID, GoalID: origin.GoalID, MilestoneID: origin.MilestoneID,
		AreaID: origin.AreaID, Title: origin.Title, AchievedOn: pgDate(date),
	})
}

func (s *Service) list(ctx context.Context, params achievementsdb.ListAchievementsParams) (Page, error) {
	// One extra row shows whether another page follows.
	limit := int(params.MaxRows)
	params.MaxRows++
	rows, err := s.queries.ListAchievements(ctx, params)
	if err != nil {
		return Page{}, err
	}
	var page Page
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		next := encodeCursor(last.AchievedOn.Time, last.ID)
		page.NextCursor = &next
	}
	page.Achievements = make([]Achievement, 0, len(rows))
	for _, row := range rows {
		page.Achievements = append(page.Achievements, fromRow(row))
	}
	return page, nil
}

func (s *Service) get(ctx context.Context, userID, id pgtype.UUID) (Achievement, error) {
	row, err := getAchievement(ctx, s.queries, userID, id)
	return fromRow(row), err
}

// CreateInTx creates an achievement of today in the caller's transaction. A title
// or description that the API would refuse returns an error matching ErrInvalidInput.
func (s *Service) CreateInTx(ctx context.Context, tx pgx.Tx, user auth.User, title, description string) (pgtype.UUID, error) {
	today, err := userDay(user, s.now())
	if err != nil {
		return pgtype.UUID{}, err
	}
	fields, err := achievementFields{
		Title:       request.Field[string]{Value: title, Set: true},
		Description: request.Field[string]{Value: description, Set: true},
	}.parse()
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	fields.AchievedOn = pgDate(today)
	row, err := insert(ctx, tx, user.ID, fields)
	return row.ID, err
}

func (s *Service) create(ctx context.Context, user auth.User, input achievementFields) (Achievement, error) {
	today, err := userDay(user, s.now())
	if err != nil {
		return Achievement{}, err
	}
	fields, err := input.parse()
	if err != nil {
		return Achievement{}, err
	}
	if err := refuseFuture(fields, achievementsdb.Achievement{}, today); err != nil {
		return Achievement{}, err
	}
	if !fields.Title.Valid {
		return Achievement{}, errInvalidTitle
	}
	if !fields.AchievedOn.Valid {
		fields.AchievedOn = pgDate(today)
	}
	var row achievementsdb.Achievement
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		if fields.AreaID.Valid {
			if err := s.areas.RequireActive(ctx, tx, user.ID, fields.AreaID); err != nil {
				return err
			}
		}
		var err error
		row, err = insert(ctx, tx, user.ID, fields)
		return err
	})
	return fromRow(row), err
}

// insert stores an achievement added by hand, and its event.
func insert(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, fields achievementsdb.UpdateAchievementParams) (achievementsdb.Achievement, error) {
	row, err := achievementsdb.New(tx).CreateAchievement(ctx, achievementsdb.CreateAchievementParams{
		UserID: userID, AreaID: fields.AreaID, Title: fields.Title.String, Description: fields.Description.String,
		AchievedOn: fields.AchievedOn, Evidence: fields.Evidence, InCv: fields.InCv.Bool,
		InPortfolio: fields.InPortfolio.Bool, LinkedinPostedOn: fields.LinkedinPostedOn,
	})
	if err != nil {
		return row, err
	}
	return row, timeline.Append(ctx, tx, userID, timeline.Event{
		Type: timeline.AchievementCreated, EntityID: row.ID, EntityDate: row.AchievedOn, Title: row.Title,
	})
}

func (s *Service) patch(ctx context.Context, user auth.User, id pgtype.UUID, input patchInput) (Achievement, error) {
	if input.empty() {
		return s.get(ctx, user.ID, id)
	}
	today, err := userDay(user, s.now())
	if err != nil {
		return Achievement{}, err
	}
	params, err := input.parse()
	if err != nil {
		return Achievement{}, err
	}
	params.UserID, params.ID = user.ID, id
	params.Archived = optionalBool(input.Archived)
	var row achievementsdb.Achievement
	// The lock is shared with goals, so an edit cannot interleave with Sync.
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := achievementsdb.New(tx)
		current, err := getAchievement(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		if err := refuseFuture(params, current, today); err != nil {
			return err
		}
		if params.AreaID.Valid && params.AreaID != current.AreaID {
			if err := s.areas.RequireActive(ctx, tx, user.ID, params.AreaID); err != nil {
				return err
			}
		}
		row, err = q.UpdateAchievement(ctx, params)
		return err
	})
	return fromRow(row), err
}

func getAchievement(ctx context.Context, q *achievementsdb.Queries, userID, id pgtype.UUID) (achievementsdb.Achievement, error) {
	row, err := q.GetAchievement(ctx, achievementsdb.GetAchievementParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound
	}
	return row, err
}

func fromRow(row achievementsdb.Achievement) Achievement {
	achievement := Achievement{
		ID: row.ID, Title: row.Title, Description: row.Description, Date: row.AchievedOn.Time.Format(time.DateOnly),
		AreaID: row.AreaID, Source: row.Source, GoalID: row.GoalID, MilestoneID: row.MilestoneID,
		Evidence: row.Evidence, InCV: row.InCv, InPortfolio: row.InPortfolio, LinkedInPostedOn: row.LinkedinPostedOn,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	if row.ArchivedAt.Valid {
		at := row.ArchivedAt.Time.UTC()
		achievement.ArchivedAt = &at
	}
	return achievement
}

func userDay(user auth.User, at time.Time) (time.Time, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("load time zone: %w", err)
	}
	return day.Of(at, loc), nil
}

func pgDate(date time.Time) pgtype.Date {
	return pgtype.Date{Time: date, Valid: true}
}
