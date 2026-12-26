package mcp

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/mcp/gate"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

func TestMCPRefusesResultAfterGrantChanges(t *testing.T) {
	s, who, _ := grantFixture(t)
	e := NewEndpoint(s, slog.New(slog.DiscardHandler))
	handle := e.watch(who)(func(ctx context.Context, _ string, _ sdk.Request) (sdk.Result, error) {
		if err := s.revokeToken(ctx, who.user.ID, who.tokenID); err != nil {
			return nil, err
		}
		return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "prepared result"}}}, nil
	})
	result, err := handle(t.Context(), "tools/call", &sdk.CallToolRequest{})
	answer, ok := result.(*sdk.CallToolResult)
	if err != nil || !ok || !answer.IsError {
		t.Fatalf("expected a refusal after revocation, got %v, %v", result, err)
	}
}

func TestMCPRefusesProposalAfterAreaOrKindIsRemoved(t *testing.T) {
	for _, field := range []string{"area", "kind"} {
		t.Run(field, func(t *testing.T) {
			s, who, area := grantFixture(t)
			ctx := t.Context()
			var update accessInput
			switch field {
			case "area":
				update.AreaIDs.Set = true
				update.AreaIDs.Value = []string{}
			case "kind":
				update.Kinds.Set = true
				update.Kinds.Value = []string{gate.Notes}
			}
			if _, err := s.patchToken(ctx, who.user.ID, who.tokenID, update); err != nil {
				t.Fatal(err)
			}
			id, err := s.propose(ctx, who, draft{kind: proposeTask, title: "Prepare report", area: area.String()})
			if id.Valid || err == nil {
				t.Fatalf("expected proposed work to be refused, got %v, %v", id, err)
			}
			var drafts int
			if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM ai_proposals WHERE user_id = $1", who.user.ID).Scan(&drafts); err != nil || drafts != 0 {
				t.Fatalf("pending proposals = %d, err = %v", drafts, err)
			}
		})
	}
}

func grantFixture(t *testing.T) (*Service, caller, pgtype.UUID) {
	t.Helper()
	pool := dbtest.New(t)
	users := auth.NewService(pool, []string{"owner@example.com"})
	s := NewService(pool, gate.New(pool, nil), users, areas.NewService(pool, nil), Creators{}, time.Now, func(pgtype.UUID) {})
	ctx := t.Context()
	var user, area pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO users (google_id, email, name) VALUES ('owner','owner@example.com','Owner') RETURNING id").Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, "INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1,'Work','blue','circle',1) RETURNING id", user).Scan(&area); err != nil {
		t.Fatal(err)
	}
	_, secret, err := s.createToken(ctx, user, access{
		name: "Test token", kinds: []string{gate.Notes, gate.Tasks}, areaIDs: []pgtype.UUID{area}, mayPropose: true,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	who, err := s.authenticate(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	return s, who, area
}
