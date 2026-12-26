package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/mcp/gate"
	"github.com/Fabverse0/viastra/backend/internal/mcp/mcpdb"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// What a proposal can become.
const (
	proposeTask        = "task"
	proposeNote        = "note"
	proposeAchievement = "achievement"
)

const (
	statusPending  = "pending"
	statusAccepted = "accepted"
	statusRejected = "rejected"
	statusUndone   = "undone"
)

const (
	// The limits are not above those of the modules, so accepting cannot fail on them.
	maxTitleRunes   = 200
	maxContentRunes = 10000
	maxPending      = 30
)

// Proposal shows exactly what accepting it stores.
type Proposal struct {
	ID        pgtype.UUID `json:"id"`
	Type      string      `json:"type"`
	Title     string      `json:"title"`
	Content   string      `json:"content"` // The notes of a task, the body of a note, or a description.
	AreaID    pgtype.UUID `json:"areaId"`
	AreaName  *string     `json:"areaName"`
	Date      pgtype.Date `json:"date"` // When a task is due, or the day of an achievement.
	Status    string      `json:"status"`
	TokenID   pgtype.UUID `json:"tokenId"`
	TokenName string      `json:"tokenName"`
	ResultID  pgtype.UUID `json:"resultId"` // What accepting made.
	CreatedAt time.Time   `json:"createdAt"`
	DecidedAt *time.Time  `json:"decidedAt"`
	UndoneAt  *time.Time  `json:"undoneAt"`
}

// ProposalPage is a page of proposals, the newest first.
type ProposalPage struct {
	Proposals  []Proposal `json:"proposals"`
	NextCursor *string    `json:"nextCursor"`
}

func proposalFromRow(row mcpdb.AiProposal, tokenName string, areaNames map[pgtype.UUID]string) Proposal {
	proposal := Proposal{
		ID: row.ID, Type: row.Kind, Title: row.Title, Content: row.Content, AreaID: row.AreaID, Date: row.ItemDate,
		Status: row.Status, TokenID: row.TokenID, TokenName: tokenName, ResultID: row.ResultID,
		CreatedAt: row.CreatedAt.Time.UTC(), DecidedAt: optionalTime(row.DecidedAt), UndoneAt: optionalTime(row.UndoneAt),
	}
	if name, ok := areaNames[row.AreaID]; ok && row.AreaID.Valid {
		proposal.AreaName = &name
	}
	return proposal
}

func (s *Service) listProposals(ctx context.Context, userID pgtype.UUID, status string, page pageQuery) (ProposalPage, error) {
	rows, err := s.queries.ListProposals(ctx, mcpdb.ListProposalsParams{
		UserID: userID, Status: status, BeforeID: page.before, MaxRows: page.maxRows(),
	})
	if err != nil {
		return ProposalPage{}, err
	}
	names, err := s.areas.Names(ctx, userID)
	if err != nil {
		return ProposalPage{}, err
	}
	rows, next := cut(page, rows, func(row mcpdb.ListProposalsRow) pgtype.UUID { return row.AiProposal.ID })
	result := ProposalPage{Proposals: make([]Proposal, 0, len(rows)), NextCursor: next}
	for _, row := range rows {
		result.Proposals = append(result.Proposals, proposalFromRow(row.AiProposal, row.TokenName, names))
	}
	return result, nil
}

// decide changes a proposal in one transaction with what follows from it. The lock of
// the areas also keeps goals, tasks and achievements from changing meanwhile.
func (s *Service) decide(
	ctx context.Context, userID, id pgtype.UUID,
	change func(tx pgx.Tx, q *mcpdb.Queries, current mcpdb.AiProposal) (mcpdb.AiProposal, error),
) (Proposal, error) {
	var row mcpdb.AiProposal
	var tokenName string
	err := s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		current, err := q.LockProposal(ctx, mcpdb.LockProposalParams{UserID: userID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		tokenName = current.TokenName
		row, err = change(tx, q, current.AiProposal)
		return err
	})
	if err != nil {
		return Proposal{}, err
	}
	names, err := s.areas.Names(ctx, userID)
	return proposalFromRow(row, tokenName, names), err
}

func (s *Service) accept(ctx context.Context, user auth.User, id pgtype.UUID) (Proposal, error) {
	return s.decide(ctx, user.ID, id, func(tx pgx.Tx, q *mcpdb.Queries, current mcpdb.AiProposal) (mcpdb.AiProposal, error) {
		if current.Status != statusPending {
			return current, errAlreadyDecided
		}
		result, err := s.store(ctx, tx, user, current)
		if errors.Is(err, areas.ErrArchived) {
			return current, errAreaArchived
		}
		if err != nil {
			return current, fmt.Errorf("store accepted proposal: %w", err)
		}
		return q.DecideProposal(ctx, mcpdb.DecideProposalParams{UserID: user.ID, ID: id, Status: statusAccepted, ResultID: result})
	})
}

func (s *Service) store(ctx context.Context, tx pgx.Tx, user auth.User, proposal mcpdb.AiProposal) (pgtype.UUID, error) {
	switch proposal.Kind {
	case proposeTask:
		return s.tasks.CreatePlainInTx(ctx, tx, user.ID, tasks.PlainTask{
			Title: proposal.Title, Notes: proposal.Content, AreaID: proposal.AreaID, DueDate: proposal.ItemDate,
		})
	case proposeNote:
		return s.notes.CreateInTx(ctx, tx, user, proposal.Title, proposal.Content)
	case proposeAchievement:
		return s.achievements.CreateDatedInTx(ctx, tx, user.ID, achievements.DatedAchievement{
			Title: proposal.Title, Description: proposal.Content, AreaID: proposal.AreaID, Date: proposal.ItemDate,
		})
	default:
		return pgtype.UUID{}, errors.New("unknown kind of proposal")
	}
}

func (s *Service) reject(ctx context.Context, userID, id pgtype.UUID) (Proposal, error) {
	return s.decide(ctx, userID, id, func(_ pgx.Tx, q *mcpdb.Queries, current mcpdb.AiProposal) (mcpdb.AiProposal, error) {
		if current.Status != statusPending {
			return current, errAlreadyDecided
		}
		return q.DecideProposal(ctx, mcpdb.DecideProposalParams{UserID: userID, ID: id, Status: statusRejected})
	})
}

// undo archives what accepting made, with whatever the user changed in it since.
func (s *Service) undo(ctx context.Context, userID, id pgtype.UUID) (Proposal, error) {
	return s.decide(ctx, userID, id, func(tx pgx.Tx, q *mcpdb.Queries, current mcpdb.AiProposal) (mcpdb.AiProposal, error) {
		if current.Status != statusAccepted {
			return current, errNotAccepted
		}
		archive := map[string]func(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) error{
			proposeTask: tasks.ArchiveInTx, proposeNote: notes.ArchiveInTx, proposeAchievement: achievements.ArchiveInTx,
		}[current.Kind]
		if err := archive(ctx, tx, userID, current.ResultID); err != nil {
			return current, fmt.Errorf("archive result of proposal: %w", err)
		}
		return q.UndoProposal(ctx, mcpdb.UndoProposalParams{UserID: userID, ID: id})
	})
}

// A draft is a proposal as an AI program sends it.
type draft struct {
	kind    string
	title   string
	content string
	area    string // The name or the ID of an open area, or empty.
	date    string // Or empty.
}

// A refusal tells an AI program what was wrong with a call. It never tells whether
// something exists that the token may not see.
type refusal string

func (r refusal) Error() string { return string(r) }

// propose stores a draft for the user to decide on. The same draft again gives the same
// proposal while that one is pending.
func (s *Service) propose(ctx context.Context, from caller, input draft) (pgtype.UUID, error) {
	params, err := s.checkDraft(ctx, from, input)
	if err != nil {
		return pgtype.UUID{}, err
	}
	var id pgtype.UUID
	created := false
	err = pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		// The lock makes the counts below hold, and revoking the token waits for it.
		_, err := q.LockToken(ctx, mcpdb.LockTokenParams{UserID: from.user.ID, ID: from.tokenID})
		if err != nil {
			return err
		}
		token, err := q.GetTokenGrant(ctx, mcpdb.GetTokenGrantParams{UserID: from.user.ID, ID: from.tokenID})
		if err != nil {
			return err
		}
		if !token.AiToken.MayPropose || !grantCovers(token, from) {
			return refusal(accessChanged)
		}
		if _, err := s.users.ActiveUser(ctx, from.user.ID); err != nil {
			if errors.Is(err, auth.ErrNotAllowed) {
				return refusal(accessChanged)
			}
			return err
		}
		id, err = q.FindPendingProposal(ctx, mcpdb.FindPendingProposalParams{
			UserID: params.UserID, TokenID: params.TokenID, Fingerprint: params.Fingerprint,
		})
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		pending, err := q.CountPendingProposals(ctx, mcpdb.CountPendingProposalsParams{UserID: params.UserID, TokenID: params.TokenID})
		if err != nil {
			return err
		}
		if pending >= maxPending {
			return refusal("Too many proposals are waiting. The user has to decide on some of them in Viastra first.")
		}
		id, err = q.CreateProposal(ctx, params)
		created = err == nil
		return err
	})
	if err == nil && created {
		s.changed(from.user.ID)
	}
	return id, err
}

func (s *Service) checkDraft(ctx context.Context, from caller, input draft) (mcpdb.CreateProposalParams, error) {
	params := mcpdb.CreateProposalParams{UserID: from.user.ID, TokenID: from.tokenID, Kind: input.kind}
	var ok bool
	if params.Title, ok = request.SingleLine(input.title, maxTitleRunes); !ok || !utf8.ValidString(input.title) {
		return params, refusal(fmt.Sprintf("The title must be one line of 1 to %d characters.", maxTitleRunes))
	}
	if !strings.ContainsFunc(params.Title, func(r rune) bool {
		return unicode.In(r, unicode.L, unicode.N, unicode.P, unicode.S)
	}) {
		return params, refusal("The title needs at least one visible character.")
	}
	params.Content = strings.ReplaceAll(input.content, "\r\n", "\n")
	if utf8.RuneCountInString(params.Content) > maxContentRunes || !utf8.ValidString(params.Content) {
		return params, refusal(fmt.Sprintf("The text must be at most %d characters.", maxContentRunes))
	}
	if hasHidden(params.Title) || hasHidden(params.Content) {
		return params, refusal("The text has invisible or control characters. Leave them out, so that the user sees all of it.")
	}
	const maxBlankLines = 2
	blankLines := 0
	for line := range strings.SplitSeq(params.Content, "\n") {
		if strings.TrimSpace(line) != "" {
			blankLines = 0
			continue
		}
		blankLines++
		if blankLines > maxBlankLines {
			return params, refusal("Use at most two consecutive blank lines.")
		}
	}
	err := s.gate.Look(ctx, from.grant, func(view *gate.View) error {
		if input.area != "" {
			area, err := findArea(view.Areas(), input.area)
			if err != nil {
				return err
			}
			params.AreaID = area.ID
		}
		today := view.Today(s.now())
		if input.date == "" {
			if input.kind == proposeAchievement {
				params.ItemDate = pgtype.Date{Time: today, Valid: true}
			}
			return nil
		}
		date, err := time.Parse(time.DateOnly, input.date)
		if err != nil || date.Year() < 2000 || date.Year() >= 2100 {
			return refusal("A date must look like 2027-01-31.")
		}
		if input.kind == proposeAchievement && date.After(today) {
			return refusal("An achievement cannot be in the future.")
		}
		params.ItemDate = pgtype.Date{Time: date, Valid: true}
		return nil
	})
	if err != nil {
		return params, err
	}
	same, err := json.Marshal([]any{params.Kind, params.Title, params.Content, params.AreaID, params.ItemDate})
	sum := sha256.Sum256(same)
	params.Fingerprint = sum[:]
	return params, err
}

func findArea(open []gate.Area, wanted string) (gate.Area, error) {
	wanted = strings.TrimSpace(wanted)
	names := make([]string, 0, len(open))
	for _, area := range open {
		if strings.EqualFold(area.Name, wanted) || area.ID.String() == wanted {
			return area, nil
		}
		names = append(names, area.Name)
	}
	if len(names) == 0 {
		return gate.Area{}, refusal("No area is open for this token. Leave the area out.")
	}
	return gate.Area{}, refusal("There is no open area with that name. Open areas: " + strings.Join(names, ", ") + ".")
}

// blank holds letters that look like nothing.
var blank = &unicode.RangeTable{
	R16: []unicode.Range16{{Lo: 0x115F, Hi: 0x1160, Stride: 1}, {Lo: 0x2800, Hi: 0x2800, Stride: 1}, {Lo: 0x3164, Hi: 0x3164, Stride: 1}, {Lo: 0xFFA0, Hi: 0xFFA0, Stride: 1}},
	R32: []unicode.Range32{{Lo: 0xE0100, Hi: 0xE01EF, Stride: 1}},
}

// hasHidden reports characters that make a text look different from what it is, such as
// those that reverse its direction. The joiners stay, because emoji and some scripts
// need them.
func hasHidden(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool {
		switch r {
		case '\n', '\t', '\u200c', '\u200d':
			return false
		}
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Co, blank)
	})
}
