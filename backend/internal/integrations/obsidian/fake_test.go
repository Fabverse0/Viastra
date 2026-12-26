package obsidian

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const testToken = "github_pat_" + "madeUpForTests1234567890"

// fakeGitHub holds one repository and answers like the Git Data API.
type fakeGitHub struct {
	t          *testing.T
	private    bool
	visibility string
	gone       bool
	protected  bool
	blobs      map[string]string
	trees      map[string]map[string]string // Every file below a tree, by path.
	commits    map[string]fakeCommit
	head       string // Empty while the repository has no commit.
	// answers replaces the answer of "METHOD /path".
	answers  map[string]func() *http.Response
	during   func(request string, r *http.Request)
	requests []string
}

type fakeCommit struct{ tree, parent, message string }

func newFake(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{
		t: t, private: true, visibility: "private", blobs: map[string]string{}, trees: map[string]map[string]string{},
		commits: map[string]fakeCommit{}, answers: map[string]func() *http.Response{},
	}
	f.commit(map[string]string{"README.md": "my vault", "Other/keep.md": "mine"})
	return f
}

func hashOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:20])
}

func (f *fakeGitHub) blob(content string) string {
	sha := blobSHA([]byte(content))
	f.blobs[sha] = content
	return sha
}

func (f *fakeGitHub) tree(files map[string]string) string {
	var lines []string
	for _, path := range slices.Sorted(maps.Keys(files)) {
		lines = append(lines, path, files[path])
	}
	sha := hashOf(append([]string{"tree"}, lines...)...)
	f.trees[sha] = files
	return sha
}

// commit adds a commit on top of the head that holds exactly these files.
func (f *fakeGitHub) commit(files map[string]string) {
	blobs := map[string]string{}
	for path, content := range files {
		blobs[path] = f.blob(content)
	}
	tree := f.tree(blobs)
	sha := hashOf("commit", tree, f.head, fmt.Sprint(len(f.commits)))
	f.commits[sha] = fakeCommit{tree: tree, parent: f.head, message: "by hand"}
	f.head = sha
}

// edit is what a person does in the repository. An empty content deletes the file.
func (f *fakeGitHub) edit(changes map[string]string) {
	files := f.files()
	for path, content := range changes {
		if content == "" {
			delete(files, path)
		} else {
			files[path] = content
		}
	}
	f.commit(files)
}

// files returns the content of every file at the head.
func (f *fakeGitHub) files() map[string]string {
	files := map[string]string{}
	if f.head == "" {
		return files
	}
	for path, sha := range f.trees[f.commits[f.head].tree] {
		files[path] = f.blobs[sha]
	}
	return files
}

// synced returns the files below a folder.
func (f *fakeGitHub) synced(folder string) map[string]string {
	files := map[string]string{}
	for path, content := range f.files() {
		if rest, ok := strings.CutPrefix(path, folder+"/"); ok {
			files[rest] = content
		}
	}
	return files
}

func (f *fakeGitHub) writes() int {
	n := 0
	for _, request := range f.requests {
		if !strings.HasPrefix(request, "GET ") {
			n++
		}
	}
	return n
}

func reply(status int, body any, header ...string) *http.Response {
	raw, _ := json.Marshal(body)
	res := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(raw))}
	for pair := range slices.Chunk(header, 2) {
		res.Header.Set(pair[0], pair[1])
	}
	return res
}

const repoPath = "/repos/octocat/vault"

func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "api.github.com" || r.Header.Get("X-GitHub-Api-Version") != apiVersion {
		f.t.Errorf("request to %s with %v", r.URL, r.Header)
	}
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		return reply(401, map[string]string{"message": "Bad credentials"}), nil
	}
	request := r.Method + " " + r.URL.Path
	f.requests = append(f.requests, request)
	if f.during != nil {
		f.during(request, r)
	}
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	if answer := f.answers[request]; answer != nil {
		return answer(), nil
	}
	rest, ok := strings.CutPrefix(r.URL.Path, repoPath)
	if !ok || f.gone {
		return reply(404, nil), nil
	}
	var body struct {
		Content, Encoding, Message, BaseTree, SHA string
		Base                                      string `json:"base_tree"`
		Tree                                      json.RawMessage
		Parents                                   []string
		Force                                     *bool
	}
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("%s: %v", request, err)
		}
	}
	empty := f.head == ""
	switch {
	case request == "GET "+repoPath:
		return reply(200, map[string]any{"full_name": "octocat/vault", "private": f.private, "visibility": f.visibility, "default_branch": "main"}), nil
	case request == "GET "+repoPath+"/git/ref/heads/main":
		if empty {
			return reply(409, map[string]string{"message": "Git Repository is empty."}), nil
		}
		return reply(200, map[string]any{"object": map[string]any{"sha": f.head}}), nil
	case r.Method == "PUT" && strings.HasPrefix(rest, "/contents/"):
		content, err := base64.StdEncoding.DecodeString(body.Content)
		if err != nil {
			f.t.Errorf("content: %v", err)
		}
		files := f.files()
		files[strings.TrimPrefix(rest, "/contents/")] = string(content)
		f.commit(files)
		return reply(201, map[string]any{}), nil
	case empty:
		return reply(409, nil), nil
	case request == "POST "+repoPath+"/git/blobs":
		return reply(201, map[string]any{"sha": f.blob(body.Content)}), nil
	case r.Method == "GET" && strings.HasPrefix(rest, "/git/blobs/"):
		content, ok := f.blobs[strings.TrimPrefix(rest, "/git/blobs/")]
		if !ok {
			return reply(404, nil), nil
		}
		return reply(200, map[string]any{"encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(content))}), nil
	case r.Method == "GET" && strings.HasPrefix(rest, "/git/commits/"):
		commit, ok := f.commits[strings.TrimPrefix(rest, "/git/commits/")]
		if !ok {
			return reply(404, nil), nil
		}
		return reply(200, map[string]any{"tree": map[string]any{"sha": commit.tree}}), nil
	case r.Method == "GET" && strings.HasPrefix(rest, "/git/trees/"):
		return f.listTree(strings.TrimPrefix(rest, "/git/trees/"), r.URL.Query().Get("recursive") != ""), nil
	case request == "POST "+repoPath+"/git/trees":
		var entries []map[string]any
		if err := json.Unmarshal(body.Tree, &entries); err != nil {
			f.t.Errorf("tree: %v", err)
		}
		files := maps.Clone(f.trees[body.Base])
		if files == nil {
			f.t.Errorf("tree on unknown base %q", body.Base)
			files = map[string]string{}
		}
		for _, entry := range entries {
			path := entry["path"].(string)
			if content, ok := entry["content"].(string); ok {
				files[path] = f.blob(content)
				continue
			}
			sha, present := entry["sha"]
			if !present || sha != nil || files[path] == "" {
				f.t.Errorf("tree entry %v", entry)
			}
			delete(files, path)
		}
		return reply(201, map[string]any{"sha": f.tree(files)}), nil
	case request == "POST "+repoPath+"/git/commits":
		var tree string
		if err := json.Unmarshal(body.Tree, &tree); err != nil || len(body.Parents) != 1 {
			f.t.Errorf("commit: %v %v", err, body.Parents)
		}
		sha := hashOf("commit", tree, body.Parents[0], body.Message)
		f.commits[sha] = fakeCommit{tree: tree, parent: body.Parents[0], message: body.Message}
		return reply(201, map[string]any{"sha": sha}), nil
	case request == "PATCH "+repoPath+"/git/refs/heads/main":
		if body.Force == nil || *body.Force {
			f.t.Errorf("force = %v", body.Force)
		}
		if f.protected || f.commits[body.SHA].parent != f.head {
			return reply(422, map[string]string{"message": "Update is not a fast forward"}), nil
		}
		f.head = body.SHA
		return reply(200, map[string]any{}), nil
	}
	f.t.Errorf("unexpected request %s", request)
	return reply(404, nil), nil
}

// listTree answers with the entries of a tree. A folder in it is a tree of its own.
func (f *fakeGitHub) listTree(sha string, recursive bool) *http.Response {
	files, ok := f.trees[sha]
	if !ok {
		return reply(404, nil)
	}
	folders := map[string]map[string]string{}
	entries := []map[string]any{}
	for path, blob := range files {
		for i := range len(path) {
			if path[i] == '/' && (recursive || !strings.Contains(path[:i], "/")) {
				if folders[path[:i]] == nil {
					folders[path[:i]] = map[string]string{}
				}
				folders[path[:i]][path[i+1:]] = blob
			}
		}
		if recursive || !strings.Contains(path, "/") {
			entries = append(entries, map[string]any{"path": path, "type": "blob", "mode": "100644", "sha": blob})
		}
	}
	for path, content := range folders {
		entries = append(entries, map[string]any{"path": path, "type": "tree", "mode": "040000", "sha": f.tree(content)})
	}
	return reply(200, map[string]any{"tree": entries, "truncated": false})
}

// blockUntilDone makes a request hang until its time is over.
func blockUntilDone(ctx context.Context) { <-ctx.Done() }
