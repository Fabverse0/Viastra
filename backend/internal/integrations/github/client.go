// Package github reads the repositories of a user and counts their own commits per
// day. It owns the github_repos and github_commit_days tables. See ADR 0023.
package github

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	apiHost = "api.github.com"
	apiBase = "https://" + apiHost
	webBase = "https://github.com/"
	// GitHub supports a version for at least 24 months after the next one.
	apiVersion = "2026-03-10"
	// A page of 100 repositories or commits usually has less than a megabyte.
	maxAnswer = 8 << 20
	perPage   = 100
	maxPages  = 10

	maxDescriptionRunes = 1000
	maxLanguageRunes    = 100
)

// validToken matches a fine-grained token. A classic one starts with ghp_ and can
// read private repositories only together with the right to change them.
var (
	validToken   = regexp.MustCompile(`^github_pat_[A-Za-z0-9_]{10,300}$`)
	classicToken = regexp.MustCompile(`^(gh[a-z]_[A-Za-z0-9_]+|[0-9a-f]{40})$`)
	validName    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)
)

type client struct {
	out *outbound.Client
	now func() time.Time
}

type account struct {
	Login string `json:"login"`
}

type listedRepo struct {
	ID          int64      `json:"id"`
	FullName    string     `json:"full_name"`
	Description *string    `json:"description"`
	Language    *string    `json:"language"`
	URL         string     `json:"html_url"`
	Private     bool       `json:"private"`
	Fork        bool       `json:"fork"`
	PushedAt    *time.Time `json:"pushed_at"`
}

type listedCommit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Author *struct {
			Date time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

func (c client) get(ctx context.Context, address string, token secret.Text, etag string) (outbound.Answer, error) {
	header := http.Header{"Accept": {"application/vnd.github+json"}, "X-Github-Api-Version": {apiVersion}}
	if etag != "" {
		header.Set("If-None-Match", etag)
	}
	answer, err := c.out.Get(ctx, address, token, header)
	if err != nil {
		return answer, err
	}
	switch answer.Status {
	case http.StatusUnauthorized:
		return answer, integrations.RefusedError{Reason: integrations.ReasonTokenRefused}
	case http.StatusForbidden, http.StatusTooManyRequests:
		// GitHub uses 403 for a limit as well as for a missing permission.
		if answer.Status == http.StatusTooManyRequests || answer.Header.Get("Retry-After") != "" ||
			answer.Header.Get("X-RateLimit-Remaining") == "0" || answer.Mentions("rate limit") {
			return answer, integrations.LimitedError{Until: answer.RetryAt(c.now())}
		}
	}
	return answer, nil
}

// account asks whose token it is.
func (c client) account(ctx context.Context, token secret.Text) (string, error) {
	answer, err := c.get(ctx, apiBase+"/user", token, "")
	if err != nil {
		return "", err
	}
	// Every token may read this. After several wrong tokens GitHub refuses everything
	// with 403 for a while, so that does not say anything about this one.
	if answer.Status == http.StatusForbidden {
		return "", integrations.LimitedError{Until: answer.RetryAt(c.now())}
	}
	if answer.Status != http.StatusOK {
		return "", answer.Error()
	}
	var who account
	if err := answer.Decode(&who); err != nil {
		return "", err
	}
	if !validName.MatchString(who.Login + "/x") {
		return "", outbound.ErrUnreadable
	}
	return who.Login, nil
}

// A listing is what the token can see.
type listing struct {
	repos []listedRepo
	// unchanged means that the list is the same as when etag was sent.
	unchanged bool
	// complete is false when there are more repositories than are read.
	complete bool
	etag     string
}

func (c client) repos(ctx context.Context, token secret.Text, etag string) (listing, error) {
	// The default order by name is stable, so that the list often stays the same.
	address := apiBase + "/user/repos?per_page=" + strconv.Itoa(perPage)
	var found listing
	for page := range maxPages {
		answer, err := c.get(ctx, address, token, etag)
		if err != nil {
			return listing{}, err
		}
		switch answer.Status {
		case http.StatusNotModified:
			return listing{unchanged: true}, nil
		case http.StatusOK:
		case http.StatusForbidden, http.StatusNotFound:
			return listing{}, integrations.RefusedError{Reason: integrations.ReasonMissingPermission}
		default:
			return listing{}, answer.Error()
		}
		var repos []listedRepo
		if err := answer.Decode(&repos); err != nil {
			return listing{}, err
		}
		found.repos = append(found.repos, repos...)
		address, etag = answer.Next(), ""
		if address == "" {
			found.complete = true
			// Only one page that is still the same means that the whole list is.
			if page == 0 {
				found.etag = answer.Header.Get("Etag")
			}
			return found, nil
		}
	}
	return found, nil
}

// A repoError is trouble with the commits of one repository. The others can still be read.
type repoError struct {
	error
	// refused means that the token may not read them.
	refused bool
}

func (e repoError) Unwrap() error { return e.error }

// commits returns when the user's commits on the default branch were written, by hash.
// complete is false when there are more than are read. GitHub looks at the committer
// date, which is never before the author date unless a clock was wrong.
func (c client) commits(ctx context.Context, token secret.Text, repo string, private bool, author string, since time.Time) (written map[string]time.Time, complete bool, err error) {
	query := url.Values{"author": {author}, "since": {since.UTC().Format(time.RFC3339)}, "per_page": {strconv.Itoa(perPage)}}
	address := apiBase + "/repos/" + repo + "/commits?" + query.Encode()
	written = map[string]time.Time{}
	for range maxPages {
		answer, err := c.get(ctx, address, token, "")
		_, refused := errors.AsType[integrations.RefusedError](err)
		_, limited := errors.AsType[integrations.LimitedError](err)
		if refused || limited {
			return nil, false, err
		}
		if err != nil {
			return nil, false, repoError{error: err}
		}
		switch {
		case answer.Status == http.StatusOK:
		case answer.Status == http.StatusConflict:
			return written, true, nil // The repository is empty.
		case answer.Status == http.StatusForbidden, answer.Status == http.StatusNotFound && private:
			// GitHub also says 404 about a private repository that a token may list but not read.
			return nil, false, repoError{error: answer.Error(), refused: true}
		case answer.Status >= 300 && answer.Status < 400:
			// It has a new name. The next list has that too.
			return nil, false, repoError{error: outbound.ErrTemporary}
		default:
			return nil, false, repoError{error: answer.Error()}
		}
		var commits []listedCommit
		if err := answer.Decode(&commits); err != nil {
			return nil, false, repoError{error: err}
		}
		for _, commit := range commits {
			if commit.SHA != "" && commit.Commit.Author != nil {
				written[commit.SHA] = commit.Commit.Author.Date
			}
		}
		if address = answer.Next(); address == "" {
			return written, true, nil
		}
	}
	return written, false, nil
}

// clean makes text from outside fit for the database and one line of a page.
func clean(text string, limit int) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, "")))
	if runes := []rune(text); len(runes) > limit {
		text = strings.TrimSpace(string(runes[:limit]))
	}
	return text
}
