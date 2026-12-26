package mcp

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/mcp/mcpdb"
)

// How a call ended.
const (
	outcomeOK      = "ok"
	outcomeRefused = "refused" // The input was wrong, or not allowed.
	outcomeFailed  = "failed"  // A fault of the server.
	outcomeLimited = "limited" // Too many calls. Written once a minute.
)

// Activity is one call of a tool. It never tells what was asked or answered.
type Activity struct {
	ID        pgtype.UUID `json:"id"`
	TokenID   pgtype.UUID `json:"tokenId"`
	TokenName string      `json:"tokenName"`
	Tool      string      `json:"tool"`
	Kinds     []string    `json:"kinds"`
	Results   int32       `json:"results"`
	Outcome   string      `json:"outcome"`
	CreatedAt time.Time   `json:"createdAt"`
}

// ActivityPage is a page of the log, the latest call first.
type ActivityPage struct {
	Items      []Activity `json:"items"`
	NextCursor *string    `json:"nextCursor"`
}

func (s *Service) listActivity(ctx context.Context, userID, tokenID pgtype.UUID, page pageQuery) (ActivityPage, error) {
	rows, err := s.queries.ListActivity(ctx, mcpdb.ListActivityParams{
		UserID: userID, TokenID: tokenID, BeforeID: page.before, MaxRows: page.maxRows(),
	})
	if err != nil {
		return ActivityPage{}, err
	}
	rows, next := cut(page, rows, func(row mcpdb.ListActivityRow) pgtype.UUID { return row.AiActivity.ID })
	result := ActivityPage{Items: make([]Activity, 0, len(rows)), NextCursor: next}
	for _, row := range rows {
		call := row.AiActivity
		result.Items = append(result.Items, Activity{
			ID: call.ID, TokenID: call.TokenID, TokenName: row.TokenName, Tool: call.Tool, Kinds: call.Kinds,
			Results: call.Results, Outcome: call.Outcome, CreatedAt: call.CreatedAt.Time.UTC(),
		})
	}
	return result, nil
}

// DeleteOldActivity keeps the log from growing forever. It is meant to run as a job.
func (s *Service) DeleteOldActivity(ctx context.Context) error {
	for {
		deleted, err := s.queries.DeleteOldActivity(ctx, mcpdb.DeleteOldActivityParams{Days: activityKeptDays, MaxRows: deleteBatch})
		if err != nil || deleted < deleteBatch {
			return err
		}
	}
}
