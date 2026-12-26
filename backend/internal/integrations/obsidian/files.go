package obsidian

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // Git names its objects with it.
	"encoding/hex"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

const (
	partGoals        = "goals"
	partNotes        = "notes"
	partDailyLog     = "dailyLog"
	partMood         = "mood"
	partReviews      = "reviews"
	partAchievements = "achievements"
	partVision       = "vision"
	partCalendar     = "calendar"

	defaultFolder  = "Viastra"
	maxFolderBytes = 120
	readmeName     = "README.md"
)

var allParts = []string{partGoals, partNotes, partDailyLog, partMood, partReviews, partAchievements, partVision, partCalendar}

// folderParts says which part each folder of the Markdown export belongs to. What
// is not listed is never sent.
var folderParts = map[string][]string{
	"goals": {partGoals}, "tasks": {partGoals}, "notes": {partNotes}, "daily-logs": {partDailyLog, partMood},
	"reviews": {partReviews}, "achievements": {partAchievements}, "vision": {partVision}, "wishlist": {partVision},
	"events": {partCalendar},
}

func selectionOf(parts []string) archive.Selection {
	return archive.Selection{
		Keep: func(path string) bool {
			folder, _, _ := strings.Cut(path, "/")
			return slices.ContainsFunc(folderParts[folder], func(part string) bool { return slices.Contains(parts, part) })
		},
		NoMood:    !slices.Contains(parts, partMood),
		NoLogText: !slices.Contains(parts, partDailyLog),
	}
}

// marker tells a folder of ours from one of the user.
const marker = "<!-- viastra-obsidian-sync -->"

const readme = marker + `
# Viastra

Folder ini ditulis oleh Viastra. Semua yang diubah atau ditambahkan di sini akan ditimpa atau dihapus pada
sinkron berikutnya. Versi lamanya masih ada di riwayat Git. Simpan catatanmu sendiri di luar folder ini.

This folder is written by Viastra. Anything changed or added here is overwritten or deleted at the next sync.
Older versions stay in the Git history. Keep your own notes outside this folder.
`

var repositoryName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)

func validRepository(name string) bool {
	owner, repo, _ := strings.Cut(name, "/")
	return repositoryName.MatchString(name) && owner != "." && owner != ".." && repo != "." && repo != ".."
}

var shaName = regexp.MustCompile(`^[0-9a-f]{40}$`)

func validSHA(sha string) bool { return shaName.MatchString(sha) }

// validFolder accepts a folder whose names work on every system as they are. That
// leaves no way to leave the folder, and none into .git or .obsidian.
func validFolder(folder string) bool {
	if len(folder) > maxFolderBytes {
		return false
	}
	for name := range strings.SplitSeq(folder, "/") {
		if name == "" || !archive.SafeName(name) {
			return false
		}
	}
	return true
}

// sameName compares names the way Windows and macOS do.
func sameName(a, b string) bool {
	fold := func(name string) string { return norm.NFC.String(cases.Fold().String(norm.NFC.String(name))) }
	return fold(a) == fold(b)
}

func blobSHA(content []byte) string {
	hash := sha1.New() //nolint:gosec // Git names its objects with it.
	// Writing to a hash never fails.
	_, _ = fmt.Fprintf(hash, "blob %d\x00", len(content))
	hash.Write(content)
	return hex.EncodeToString(hash.Sum(nil))
}

// A collector takes the Markdown files and keeps only those that differ from what
// the folder holds, so that an unchanged vault needs no memory.
type collector struct {
	remote  map[string]string // The blob of each file in the folder.
	seen    map[string]bool
	changed []change
	path    string
	buf     bytes.Buffer
}

func newCollector(remote map[string]string) *collector {
	return &collector{remote: remote, seen: map[string]bool{}}
}

func (c *collector) Create(path string) (io.Writer, error) {
	c.finish()
	// The names come from titles. This is the last look before they become paths.
	for name := range strings.SplitSeq(path, "/") {
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `\`+"\x00") {
			return nil, fmt.Errorf("a file would leave the folder")
		}
	}
	c.path = path
	return &c.buf, nil
}

func (c *collector) finish() {
	if c.path == "" {
		return
	}
	c.seen[c.path] = true
	if content := c.buf.Bytes(); c.remote[c.path] != blobSHA(content) {
		c.changed = append(c.changed, change{path: c.path, content: append([]byte{}, content...)})
	}
	c.path = ""
	c.buf.Reset()
}

// gone returns the files of the folder that were not written again.
func (c *collector) gone() []change {
	var gone []change
	for path := range c.remote {
		if !c.seen[path] {
			gone = append(gone, change{path: path})
		}
	}
	slices.SortFunc(gone, func(a, b change) int { return strings.Compare(a.path, b.path) })
	return gone
}
