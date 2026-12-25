package github

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/integrations/github/githubdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// Import writes the repositories of an export to an account without any. The user
// connects GitHub again after it.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	known := map[int64]bool{}
	repos := archive.Read(in, archive.Table[exportedRepo]{
		Name: "githubRepos", Kind: timeline.EntityRepo, Optional: true,
		Nullable: []string{"language", "pushedAt", "inTimeline", "countedPushedAt", "missingSince"},
	}, func(row *exportedRepo) (stored githubdb.RestoreReposParams, err error) {
		if row.GithubID <= 0 || known[row.GithubID] {
			return stored, archive.Invalid("githubId")
		}
		known[row.GithubID] = true
		if !validName.MatchString(row.FullName) {
			return stored, archive.Invalid("fullName")
		}
		if row.Description != clean(row.Description, maxDescriptionRunes) {
			return stored, archive.Invalid("description")
		}
		if row.Language != nil && (*row.Language == "" || *row.Language != clean(*row.Language, maxLanguageRunes)) {
			return stored, archive.Invalid("language")
		}
		if row.Url != webBase+row.FullName {
			return stored, archive.Invalid("url")
		}
		stored = githubdb.RestoreReposParams{
			ID: in.ID(row.ID), UserID: userID, GithubID: row.GithubID, FullName: row.FullName, Description: row.Description,
			Url: row.Url, Private: row.Private, PushedAt: row.PushedAt, PortfolioCandidate: row.PortfolioCandidate,
			CountedPushedAt: row.CountedPushedAt, MissingSince: row.MissingSince, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		if row.Language != nil {
			stored.Language = pgtype.Text{String: *row.Language, Valid: true}
		}
		if row.InTimeline != nil {
			stored.InTimeline = pgtype.Bool{Bool: *row.InTimeline, Valid: true}
		}
		return stored, nil
	})
	type key struct {
		repo pgtype.UUID
		day  int64
	}
	counted := map[key]bool{}
	days := archive.Read(in, archive.Table[exportedCommitDay]{
		Name: "githubCommitDays", Optional: true,
	}, func(row *exportedCommitDay) (stored githubdb.RestoreCommitDaysParams, err error) {
		if _, err := in.Refer("repoId", timeline.EntityRepo, &row.RepoID); err != nil {
			return stored, err
		}
		at := key{row.RepoID, row.Day.Time.Unix()}
		if counted[at] || row.Day.Time.After(in.LatestDay()) {
			return stored, archive.Invalid("day")
		}
		counted[at] = true
		if row.Commits < 0 {
			return stored, archive.Invalid("commits")
		}
		row.UserID = userID
		return githubdb.RestoreCommitDaysParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := githubdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreRepos(ctx, repos); err != nil {
			return err
		}
		_, err = q.RestoreCommitDays(ctx, days)
		return err
	}
}
