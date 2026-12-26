package obsidian

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	apiHost = "api.github.com"
	apiBase = "https://" + apiHost
	// GitHub supports a version for at least 24 months after the next one.
	apiVersion = "2026-03-10"
	// The list of a folder with 10,000 files has about 4 MB.
	maxAnswer = 16 << 20
)

// A repository is one repository, seen with one token.
type repository struct {
	out   *outbound.Client
	now   func() time.Time
	token secret.Text
	name  string // With its owner.
}

// call sends one request. A refused token and a limit are errors, any other status
// is for the caller. into is filled after a 200 or 201.
func (r repository) call(ctx context.Context, method, path string, body, into any) (outbound.Answer, error) {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return outbound.Answer{}, err
		}
	}
	header := http.Header{"Accept": {"application/vnd.github+json"}, "X-Github-Api-Version": {apiVersion}}
	answer, err := r.out.Send(ctx, method, apiBase+"/repos/"+r.name+path, r.token, header, raw)
	if err != nil {
		return answer, err
	}
	switch {
	case answer.Status == http.StatusUnauthorized:
		return answer, integrations.RefusedError{Reason: integrations.ReasonTokenRefused}
	// GitHub uses 403 for a limit as well as for a missing permission.
	case answer.Status == http.StatusTooManyRequests,
		answer.Status == http.StatusForbidden && (answer.Header.Get("Retry-After") != "" ||
			answer.Header.Get("X-RateLimit-Remaining") == "0" || answer.Mentions("rate limit")):
		return answer, integrations.LimitedError{Until: answer.RetryAt(r.now())}
	case answer.Status == http.StatusForbidden:
		return answer, integrations.RefusedError{Reason: integrations.ReasonMissingPermission}
	case answer.Status >= 500:
		return answer, answer.Error()
	case into != nil && (answer.Status == http.StatusOK || answer.Status == http.StatusCreated):
		return answer, answer.Decode(into)
	}
	return answer, nil
}

// expect is call for a request that has only one good answer.
func (r repository) expect(ctx context.Context, status int, method, path string, body, into any) error {
	answer, err := r.call(ctx, method, path, body, into)
	if err == nil && answer.Status != status {
		err = answer.Error()
	}
	return err
}

// private returns the default branch. A repository that others can read is refused.
func (r repository) private(ctx context.Context) (fullName, branch string, err error) {
	var found struct {
		FullName      string `json:"full_name"`
		Private       bool   `json:"private"`
		Visibility    string `json:"visibility"`
		DefaultBranch string `json:"default_branch"`
	}
	answer, err := r.call(ctx, http.MethodGet, "", nil, &found)
	switch {
	case err != nil:
		return "", "", err
	// A renamed repository answers with a redirect, which is not followed.
	case answer.Status == http.StatusNotFound || answer.Status >= 300 && answer.Status < 400:
		return "", "", integrations.RefusedError{Reason: reasonNotFound}
	case answer.Status != http.StatusOK:
		return "", "", answer.Error()
	case !found.Private || found.Visibility != "" && found.Visibility != "private":
		return "", "", integrations.RefusedError{Reason: reasonPublic}
	case !validRepository(found.FullName) || found.DefaultBranch == "":
		return "", "", outbound.ErrUnreadable
	}
	return found.FullName, found.DefaultBranch, nil
}

func refPath(kind, branch string) string {
	parts := strings.Split(branch, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return "/git/" + kind + "/heads/" + strings.Join(parts, "/")
}

// head returns the commit of the branch, or nothing while the repository is empty.
func (r repository) head(ctx context.Context, branch string) (string, error) {
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	answer, err := r.call(ctx, http.MethodGet, refPath("ref", branch), nil, &ref)
	switch {
	case err != nil:
		return "", err
	case answer.Status == http.StatusConflict || answer.Status == http.StatusNotFound:
		return "", nil
	case answer.Status != http.StatusOK || !validSHA(ref.Object.SHA):
		return "", answer.Error()
	}
	return ref.Object.SHA, nil
}

// createFirst makes the first commit. The Git database of an empty repository
// cannot be used.
func (r repository) createFirst(ctx context.Context, path, message string, content []byte) error {
	parts := strings.Split(path, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	answer, err := r.call(ctx, http.MethodPut, "/contents/"+strings.Join(parts, "/"),
		map[string]string{"message": message, "content": base64.StdEncoding.EncodeToString(content)}, nil)
	switch {
	case err != nil:
		return err
	case answer.Status == http.StatusNotFound:
		return integrations.RefusedError{Reason: integrations.ReasonMissingPermission}
	case answer.Status != http.StatusCreated && answer.Status != http.StatusOK:
		return answer.Error()
	}
	return nil
}

// canWrite creates a blob that nothing uses. It tells whether the token may write.
func (r repository) canWrite(ctx context.Context) error {
	answer, err := r.call(ctx, http.MethodPost, "/git/blobs", map[string]string{"content": "Viastra", "encoding": "utf-8"}, nil)
	switch {
	case err != nil:
		return err
	case answer.Status == http.StatusNotFound:
		return integrations.RefusedError{Reason: integrations.ReasonMissingPermission}
	case answer.Status != http.StatusCreated:
		return answer.Error()
	}
	return nil
}

func (r repository) blob(ctx context.Context, sha string) ([]byte, error) {
	var blob struct {
		Content string `json:"content"`
	}
	if err := r.expect(ctx, http.StatusOK, http.MethodGet, "/git/blobs/"+sha, nil, &blob); err != nil {
		return nil, err
	}
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(blob.Content, "\n", ""))
	if err != nil {
		return nil, outbound.ErrUnreadable
	}
	return content, nil
}

func (r repository) treeOf(ctx context.Context, commit string) (string, error) {
	var found struct {
		Tree struct {
			SHA string `json:"sha"`
		} `json:"tree"`
	}
	if err := r.expect(ctx, http.StatusOK, http.MethodGet, "/git/commits/"+commit, nil, &found); err != nil {
		return "", err
	}
	if !validSHA(found.Tree.SHA) {
		return "", outbound.ErrUnreadable
	}
	return found.Tree.SHA, nil
}

type treeEntry struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
}

func (r repository) list(ctx context.Context, tree string, recursive bool) ([]treeEntry, error) {
	path := "/git/trees/" + tree
	if recursive {
		path += "?recursive=1"
	}
	var found struct {
		Tree      []treeEntry `json:"tree"`
		Truncated bool        `json:"truncated"`
	}
	if err := r.expect(ctx, http.StatusOK, http.MethodGet, path, nil, &found); err != nil {
		return nil, err
	}
	if found.Truncated {
		return nil, integrations.RefusedError{Reason: reasonTooLarge}
	}
	for _, entry := range found.Tree {
		if !validSHA(entry.SHA) {
			return nil, outbound.ErrUnreadable
		}
	}
	return found.Tree, nil
}

// A change writes a file, or deletes it while Content is nil.
type change struct {
	path    string
	content []byte
}

func (c change) MarshalJSON() ([]byte, error) {
	entry := map[string]any{"path": c.path, "mode": "100644", "type": "blob"}
	if c.content == nil {
		entry["sha"] = nil
	} else {
		entry["content"] = string(c.content)
	}
	return json.Marshal(entry)
}

func (r repository) createTree(ctx context.Context, base string, changes []change) (string, error) {
	var made struct {
		SHA string `json:"sha"`
	}
	body := map[string]any{"base_tree": base, "tree": changes}
	if err := r.expect(ctx, http.StatusCreated, http.MethodPost, "/git/trees", body, &made); err != nil {
		return "", err
	}
	if !validSHA(made.SHA) {
		return "", outbound.ErrUnreadable
	}
	return made.SHA, nil
}

func (r repository) createCommit(ctx context.Context, message, tree, parent string) (string, error) {
	var made struct {
		SHA string `json:"sha"`
	}
	body := map[string]any{"message": message, "tree": tree, "parents": []string{parent}}
	if err := r.expect(ctx, http.StatusCreated, http.MethodPost, "/git/commits", body, &made); err != nil {
		return "", err
	}
	if !validSHA(made.SHA) {
		return "", outbound.ErrUnreadable
	}
	return made.SHA, nil
}

// move puts the branch on the commit, never by force. It reports false when GitHub
// does not allow that, because the branch moved or is protected.
func (r repository) move(ctx context.Context, branch, commit string) (bool, error) {
	answer, err := r.call(ctx, http.MethodPatch, refPath("refs", branch), map[string]any{"sha": commit, "force": false}, nil)
	switch {
	case err != nil:
		return false, err
	case answer.Status == http.StatusOK:
		return true, nil
	case answer.Status == http.StatusUnprocessableEntity || answer.Status == http.StatusConflict:
		return false, nil
	}
	return false, answer.Error()
}
