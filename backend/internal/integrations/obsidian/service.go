// Package obsidian writes what a user chooses as Markdown files into a private
// GitHub repository, which Obsidian can pull. It only writes, and only inside one
// folder. It owns the obsidian_settings table. See ADR 0025.
package obsidian

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/obsidian/obsidiandb"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	provider = "obsidian"
	// Shorter than an hour, so that a scheduler that calls every 30 minutes and is a
	// little early does not make it an hour and a half.
	syncInterval = 55 * time.Minute
	// A branch that keeps moving is left for the next run.
	maxAttempts = 3
	// What is uploaded at once. A request may take ten seconds.
	batchFiles = 100
	batchBytes = 768 << 10
	// For the commit of what was uploaded when the time ran out.
	commitTime = 15 * time.Second

	reasonPublic        = "repository_public"
	reasonNotFound      = "repository_not_found"
	reasonFolderTaken   = "folder_taken"
	reasonTooLarge      = "folder_too_large"
	reasonBranchRefused = "branch_refused"
)

type inputError string

func (e inputError) Error() string { return string(e) }

const (
	errInvalidToken      inputError = "invalid_token"
	errClassicToken      inputError = "classic_token"
	errInvalidRepository inputError = "invalid_repository"
	errInvalidFolder     inputError = "invalid_folder"
	errInvalidParts      inputError = "invalid_parts"
)

var (
	validToken   = regexp.MustCompile(`^github_pat_[A-Za-z0-9_]{10,300}$`)
	classicToken = regexp.MustCompile(`^(gh[a-z]_[A-Za-z0-9_]+|[0-9a-f]{40})$`)

	errMoved = errors.New("the branch moved")
)

// Markdown writes the chosen Markdown files of a user to target.
type Markdown func(
	ctx context.Context, userID pgtype.UUID, loc *time.Location, selection archive.Selection, target archive.Target,
) error

// Settings says what is sent and where.
type Settings struct {
	// Repository is empty before the first connection.
	Repository string   `json:"repository"`
	Folder     string   `json:"folder"`
	Parts      []string `json:"parts"`
}

type Service struct {
	pool         *pgxpool.Pool
	queries      *obsidiandb.Queries
	integrations *integrations.Service
	markdown     Markdown
	out          *outbound.Client
	now          func() time.Time
	logger       *slog.Logger
	// running holds the IDs of the users whose sync is under way.
	running sync.Map
}

// NewService takes a nil transport for the network.
func NewService(
	pool *pgxpool.Pool, integrationService *integrations.Service, markdown Markdown,
	transport http.RoundTripper, now func() time.Time, logger *slog.Logger,
) *Service {
	return &Service{
		pool: pool, queries: obsidiandb.New(pool), integrations: integrationService, markdown: markdown,
		out: outbound.New(apiHost, maxAnswer, transport), now: now, logger: logger,
	}
}

// Source is what a job runs.
func (s *Service) Source() integrations.Source {
	return integrations.Source{Provider: provider, Interval: syncInterval, Sync: s.sync}
}

func (s *Service) repository(token secret.Text, name string) repository {
	return repository{out: s.out, now: s.now, token: token, name: name}
}

func cleanFolder(folder string) (string, error) {
	folder = norm.NFC.String(folder)
	if folder == "" {
		return defaultFolder, nil
	}
	if !validFolder(folder) {
		return "", errInvalidFolder
	}
	return folder, nil
}

func cleanParts(parts []string) ([]string, error) {
	for _, part := range parts {
		if !slices.Contains(allParts, part) {
			return nil, errInvalidParts
		}
	}
	chosen := []string{}
	for _, part := range allParts {
		if slices.Contains(parts, part) {
			chosen = append(chosen, part)
		}
	}
	return chosen, nil
}

type connection struct {
	token, repository, folder string
	parts                     []string
}

// connect checks the token and the repository once and stores both. It sends nothing
// of the user yet.
func (s *Service) connect(ctx context.Context, userID pgtype.UUID, input connection) error {
	raw := strings.TrimSpace(input.token)
	if classicToken.MatchString(raw) {
		return errClassicToken
	}
	if !validToken.MatchString(raw) {
		return errInvalidToken
	}
	name := strings.TrimSpace(input.repository)
	if !validRepository(name) {
		return errInvalidRepository
	}
	folder, err := cleanFolder(input.folder)
	if err != nil {
		return err
	}
	parts, err := cleanParts(input.parts)
	if err != nil {
		return err
	}
	if !s.integrations.CanStore() {
		return secret.ErrNoKey
	}
	token := secret.New(raw)
	repo := s.repository(token, name)
	fullName, branch, err := repo.private(ctx)
	if err != nil {
		return err
	}
	head, err := repo.head(ctx, branch)
	switch {
	case err != nil:
		return err
	case head == "":
		err = repo.createFirst(ctx, folder+"/"+readmeName, s.message(), []byte(readme))
	default:
		err = repo.canWrite(ctx)
	}
	if err != nil {
		return err
	}
	err = s.queries.SaveSettings(ctx, obsidiandb.SaveSettingsParams{UserID: userID, Repository: fullName, Folder: folder, Parts: parts})
	if err != nil {
		return fmt.Errorf("save obsidian settings: %w", err)
	}
	return s.integrations.ConnectAccount(ctx, userID, provider, fullName, nil, integrations.Tokens{Access: token})
}

func (s *Service) settings(ctx context.Context, userID pgtype.UUID) (Settings, error) {
	row, err := s.queries.GetSettings(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{Folder: defaultFolder, Parts: []string{}}, nil
	}
	return toSettings(row), err
}

// change updates the folder or the parts. A nil folder or parts stays as it is.
func (s *Service) change(ctx context.Context, userID pgtype.UUID, folder *string, parts *[]string) (Settings, error) {
	params := obsidiandb.UpdateSettingsParams{UserID: userID}
	if folder != nil {
		clean, err := cleanFolder(*folder)
		if err != nil {
			return Settings{}, err
		}
		params.Folder = pgtype.Text{String: clean, Valid: true}
	}
	if parts != nil {
		clean, err := cleanParts(*parts)
		if err != nil {
			return Settings{}, err
		}
		params.Parts = clean
	}
	row, err := s.queries.UpdateSettings(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, integrations.ErrNotConnected
	}
	if err != nil {
		return Settings{}, fmt.Errorf("update obsidian settings: %w", err)
	}
	return toSettings(row), s.integrations.MakeDue(ctx, userID, provider, s.now())
}

func toSettings(row obsidiandb.ObsidianSetting) Settings {
	return Settings{Repository: row.Repository, Folder: row.Folder, Parts: row.Parts}
}

// message names no title, so that the history of the repository tells nothing.
func (s *Service) message() string { return "Viastra sync " + s.now().UTC().Format(time.RFC3339) }

func (s *Service) busy(userID pgtype.UUID) bool {
	_, running := s.running.Load(userID)
	return running
}

func (s *Service) sync(ctx context.Context, conn integrations.Connection, user auth.User) (string, error) {
	if _, running := s.running.LoadOrStore(user.ID, true); running {
		return "", integrations.ErrUnfinished
	}
	defer s.running.Delete(user.ID)
	settings, err := s.queries.GetSettings(ctx, user.ID)
	if err != nil {
		return "", fmt.Errorf("get obsidian settings: %w", err)
	}
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return "", errors.New("load the time zone of the user")
	}
	repo := s.repository(conn.Tokens.Access, settings.Repository)
	// Every time, because a repository can turn public at any moment.
	fullName, branch, err := repo.private(ctx)
	if err != nil {
		return "", err
	}
	for range maxAttempts {
		err = s.push(ctx, repo, branch, conn, settings, loc)
		if !errors.Is(err, errMoved) {
			return fullName, err
		}
	}
	return "", fmt.Errorf("the branch keeps moving: %w", outbound.ErrTemporary)
}

// push makes the folder hold the chosen files, in at most one commit. It returns
// errMoved when it has to start over.
func (s *Service) push(
	ctx context.Context, repo repository, branch string, conn integrations.Connection,
	settings obsidiandb.ObsidianSetting, loc *time.Location,
) error {
	head, err := repo.head(ctx, branch)
	if err != nil {
		return err
	}
	if head == "" {
		if err := repo.createFirst(ctx, settings.Folder+"/"+readmeName, s.message(), []byte(readme)); err != nil {
			return err
		}
		return errMoved
	}
	root, err := repo.treeOf(ctx, head)
	if err != nil {
		return err
	}
	remote, err := s.folder(ctx, repo, root, settings.Folder)
	if err != nil {
		return err
	}
	if !settings.Claimed {
		if err := checkOwnership(ctx, repo, remote); err != nil {
			return err
		}
	}

	files := newCollector(remote)
	// First, so that even a commit of a part of the files marks the folder as ours.
	w, err := files.Create(readmeName)
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(readme)); err != nil {
		return err
	}
	if err := s.markdown(ctx, conn.UserID, loc, selectionOf(settings.Parts), files); err != nil {
		return fmt.Errorf("write the Markdown: %w", err)
	}
	files.finish()

	// Deletions come last, so that a commit of a part never loses a file whose new
	// version is not there yet.
	changes := append(files.changed, files.gone()...)
	tree, unfinished := root, false
	for len(changes) > 0 {
		n, size := 0, 0
		for n < len(changes) && n < batchFiles && (n == 0 || size+len(changes[n].content) <= batchBytes) {
			size += len(changes[n].content)
			n++
		}
		batch := make([]change, n)
		for i, c := range changes[:n] {
			batch[i] = change{path: settings.Folder + "/" + c.path, content: c.content}
		}
		next, err := repo.createTree(ctx, tree, batch)
		if err != nil {
			if ctx.Err() == nil {
				return err
			}
			unfinished = true
			break
		}
		tree, changes = next, changes[n:]
	}
	if tree == root {
		if unfinished {
			return integrations.ErrUnfinished
		}
		return s.queries.SetClaimed(ctx, obsidiandb.SetClaimedParams{UserID: conn.UserID, Version: settings.Version})
	}
	// What was uploaded is kept, also when the time is over.
	keep, cancel := context.WithTimeout(context.WithoutCancel(ctx), commitTime)
	defer cancel()
	if err := s.commit(keep, repo, branch, conn, settings, head, tree); err != nil {
		return err
	}
	if unfinished {
		return integrations.ErrUnfinished
	}
	return nil
}

// commit moves the branch to the new tree. It does that only while the connection
// and the settings are still those that the files were made with, and keeps them so
// for the length of one request, because Git does not forget.
func (s *Service) commit(
	ctx context.Context, repo repository, branch string, conn integrations.Connection,
	settings obsidiandb.ObsidianSetting, head, tree string,
) error {
	commit, err := repo.createCommit(ctx, s.message(), tree, head)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.integrations.Hold(ctx, tx, conn); err != nil {
			return err
		}
		q := s.queries.WithTx(tx)
		version, err := q.HoldSettings(ctx, conn.UserID)
		if err != nil {
			return fmt.Errorf("hold obsidian settings: %w", err)
		}
		if version != settings.Version {
			return integrations.ErrTokensChanged
		}
		moved, err := repo.move(ctx, branch, commit)
		if err != nil {
			return err
		}
		if !moved {
			now, err := repo.head(ctx, branch)
			switch {
			case err != nil:
				return err
			case now != head:
				return errMoved
			}
			return integrations.RefusedError{Reason: reasonBranchRefused}
		}
		return q.SetClaimed(ctx, obsidiandb.SetClaimedParams{UserID: conn.UserID, Version: version})
	})
}

// folder lists the files below the folder by path, with their blobs. Only the
// folder and the ones above it are asked for.
func (s *Service) folder(ctx context.Context, repo repository, root, folder string) (map[string]string, error) {
	tree := root
	for name := range strings.SplitSeq(folder, "/") {
		entries, err := repo.list(ctx, tree, false)
		if err != nil {
			return nil, err
		}
		tree = ""
		for _, entry := range entries {
			switch {
			case entry.Path == name && entry.Type == "tree":
				tree = entry.SHA
			// A file, or a folder that Windows takes for the same one.
			case sameName(entry.Path, name):
				return nil, integrations.RefusedError{Reason: reasonFolderTaken}
			}
		}
		if tree == "" {
			return map[string]string{}, nil
		}
	}
	entries, err := repo.list(ctx, tree, true)
	if err != nil {
		return nil, err
	}
	files := map[string]string{}
	for _, entry := range entries {
		if entry.Type != "tree" {
			files[entry.Path] = entry.SHA
		}
	}
	return files, nil
}

// checkOwnership refuses a folder that holds files and was not written by Viastra,
// because everything in it would be deleted.
func checkOwnership(ctx context.Context, repo repository, remote map[string]string) error {
	if len(remote) == 0 || remote[readmeName] == blobSHA([]byte(readme)) {
		return nil
	}
	if sha := remote[readmeName]; sha != "" {
		content, err := repo.blob(ctx, sha)
		if err != nil {
			return err
		}
		if strings.HasPrefix(string(content), marker) {
			return nil
		}
	}
	return integrations.RefusedError{Reason: reasonFolderTaken}
}
