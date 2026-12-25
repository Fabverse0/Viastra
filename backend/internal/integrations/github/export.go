package github

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/integrations/github/githubdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedRepo struct {
	ID                 pgtype.UUID        `json:"id"`
	UserID             pgtype.UUID        `json:"-"`
	GithubID           int64              `json:"githubId"`
	FullName           string             `json:"fullName"`
	Description        string             `json:"description"`
	Language           *string            `json:"language"`
	Url                string             `json:"url"`
	Private            bool               `json:"private"`
	PushedAt           pgtype.Timestamptz `json:"pushedAt"`
	PortfolioCandidate bool               `json:"portfolioCandidate"`
	InTimeline         *bool              `json:"inTimeline"`
	CountedPushedAt    pgtype.Timestamptz `json:"countedPushedAt"`
	MissingSince       pgtype.Timestamptz `json:"missingSince"`
	CreatedAt          pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt          pgtype.Timestamptz `json:"updatedAt"`
}

type exportedCommitDay struct {
	RepoID       pgtype.UUID        `json:"repoId"`
	UserID       pgtype.UUID        `json:"-"`
	Day          pgtype.Date        `json:"day"`
	Commits      int32              `json:"commits"`
	LastCommitAt pgtype.Timestamptz `json:"lastCommitAt"`
	CreatedAt    pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt    pgtype.Timestamptz `json:"updatedAt"`
}

// Export writes the user's repositories and the commits per day. The token is not part
// of it. There is no Markdown, because GitHub is where people read about a repository.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := githubdb.New(tx)
	if err := out.Table("githubRepos"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last githubdb.GithubRepo) ([]githubdb.GithubRepo, error) {
		return q.ExportRepos(ctx, githubdb.ExportReposParams{UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		exported := exportedRepo{
			ID: row.ID, GithubID: row.GithubID, FullName: row.FullName, Description: row.Description, Language: archive.TextOrNil(row.Language),
			Url: row.Url, Private: row.Private, PushedAt: row.PushedAt, PortfolioCandidate: row.PortfolioCandidate,
			CountedPushedAt: row.CountedPushedAt, MissingSince: row.MissingSince, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		if row.InTimeline.Valid {
			exported.InTimeline = &row.InTimeline.Bool
		}
		if err := out.Row(exported); err != nil {
			return err
		}
	}
	if err := out.Table("githubCommitDays"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last githubdb.GithubCommitDay) ([]githubdb.GithubCommitDay, error) {
		return q.ExportCommitDays(ctx, githubdb.ExportCommitDaysParams{
			UserID: userID, AfterRepoID: last.RepoID, AfterDay: last.Day, MaxRows: archive.PageSize,
		})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedCommitDay(row)); err != nil {
			return err
		}
	}
	return nil
}
