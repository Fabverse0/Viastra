// Package notionimport makes notes of the pages in a "Markdown & CSV" export of Notion.
// It owns no table: the notes module does all reading and writing. docs/adr/0024 tells
// how such an export is built and what is not certain about it.
package notionimport

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/i18n"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

// Reasons for leaving something out.
const (
	reasonEmpty         = "empty"
	reasonTooLong       = "too_long"
	reasonUnreadable    = "unreadable"
	reasonUnsafe        = "unsafe_path"
	reasonOnlyTable     = "database_without_pages"
	reasonDuplicate     = "duplicate"
	maxListed           = 100
	maxTitles           = 5
	batchNotes          = 200
	batchBytes          = 4 << 20
	maxLinksPerNote     = 200
	contentKeyPrefix    = "content-"
	contentKeyHexDigits = 32
)

var untitledText = i18n.Text{ID: "Tanpa judul", EN: "Untitled"}

// A LeftOut names something in the file that does not become a note.
type LeftOut struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Result tells what an import did, or for a dry run what it would do.
type Result struct {
	DryRun        bool `json:"dryRun"`
	Notes         int  `json:"notes"`
	FromDatabases int  `json:"fromDatabases"` // How many of the notes are rows.
	Existing      int  `json:"existing"`      // Pages that are notes already.
	Images        int  `json:"images"`
	Files         int  `json:"files"`
	BrokenLinks   int  `json:"brokenLinks"` // To pages that are not in the file.
	Repaired      int  `json:"repaired"`    // Notes with characters that could not be read.
	// Titles are the first few of the new notes.
	Titles       []string  `json:"titles"`
	LeftOut      []LeftOut `json:"leftOut"`
	LeftOutTotal int       `json:"leftOutTotal"`
}

func (r *Result) leaveOut(name, reason string) {
	r.LeftOutTotal++
	if len(r.LeftOut) < maxListed {
		r.LeftOut = append(r.LeftOut, LeftOut{Name: shorten(cleanLine(strings.ToValidUTF8(name, "\ufffd"))), Reason: reason})
	}
}

// titleOf is how Notion shows the page or the database of a file.
func (j *job) titleOf(name string) string {
	title, _ := splitName(path.Base(strings.ToValidUTF8(name, "\ufffd")))
	if title == "" {
		return untitledText.In(j.locale)
	}
	return title
}

// Service imports exports of Notion.
type Service struct {
	notes  *notes.Service
	limits limits
	now    func() time.Time
}

func NewService(noteService *notes.Service, now func() time.Time) *Service {
	return &Service{notes: noteService, limits: defaultLimits, now: now}
}

// run imports all of the file or nothing. A dry run converts every page as well, so
// that only the writing is missing.
func (s *Service) run(ctx context.Context, user auth.User, file io.ReaderAt, size int64, dryRun bool) (Result, error) {
	src, err := openSource(file, size, s.limits)
	if err != nil {
		return Result{}, err
	}
	defer src.close()
	zone, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return Result{}, err
	}
	job := &job{
		source: src, locale: user.Locale, zone: zone, now: s.now(), maxLinks: s.limits.links, maxText: s.limits.text,
		tableRoom: s.limits.entries,
		result:    Result{DryRun: dryRun, Titles: []string{}, LeftOut: []LeftOut{}},
		byPath:    map[string]string{}, attachments: map[string]bool{}, folders: map[string]*database{}, tables: map[string][]*database{},
	}
	if err := job.index(ctx); err != nil {
		return Result{}, err
	}
	if dryRun {
		if job.existing, err = s.notes.NotionNotes(ctx, user.ID); err != nil {
			return Result{}, err
		}
		err = job.convert(ctx, func(amount int) ([]pgtype.UUID, error) {
			ids := make([]pgtype.UUID, amount)
			for i := range ids {
				ids[i].Valid = true
			}
			return ids, nil
		}, func([]notes.ImportedNote) error { return nil })
		return job.result, err
	}
	err = s.notes.ImportNotion(ctx, user.ID, func(to *notes.NotionImport) error {
		job.existing = to.Existing
		return job.convert(ctx,
			func(amount int) ([]pgtype.UUID, error) { return to.NewIDs(ctx, amount) },
			func(batch []notes.ImportedNote) error { return to.Add(ctx, batch) })
	})
	return job.result, err
}

// A job is one import. Pages stay in the zip until it is their turn, and only their
// names and keys are in memory.
type job struct {
	source   *source
	locale   string
	zone     *time.Location
	now      time.Time
	maxLinks int
	maxText  int64
	// How many more titles and columns of tables are kept.
	tableRoom int
	result    Result

	pages  []pageEntry
	byPath map[string]string // The keys of pages without an ID in their name.
	// attachments are the files that are neither a page nor a table.
	attachments map[string]bool
	folders     map[string]*database   // By the folder with the pages of the rows.
	tables      map[string][]*database // By the folder that the CSV file is in.
	existing    map[string]pgtype.UUID
}

type pageEntry struct {
	file *zip.File
	name string // The path inside the export.
	key  string // Says whether two pages are the same one.
	db   *database
}

// index finds out which pages there are and which of them can become a note.
func (j *job) index(ctx context.Context) error {
	var pages []*zip.File
	for _, entry := range j.source.entries {
		name := entry.Name
		if strings.HasSuffix(name, "/") || isNoise(name) {
			continue
		}
		if isUnsafe(entry) {
			j.result.leaveOut(name, reasonUnsafe)
			continue
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".md":
			pages = append(pages, entry)
		case ".csv":
			if err := j.addTable(entry); err != nil {
				return err
			}
		default:
			j.attachments[name] = true
			if isImage(name) {
				j.result.Images++
			} else {
				j.result.Files++
			}
		}
	}
	if len(pages) == 0 {
		return errNoPages
	}
	j.markFolders(pages)
	seen := make(map[string][sha256.Size]byte, len(pages))
	for _, entry := range pages {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := j.addPage(entry, seen); err != nil {
			return err
		}
	}
	for _, list := range j.tables {
		for _, db := range list {
			if db.pages == 0 && len(db.titles) > 0 {
				j.result.leaveOut(db.name, reasonOnlyTable)
			}
		}
	}
	return nil
}

// addTable reads a CSV file. A database has one with the columns of its view and one
// with all of them.
func (j *job) addTable(entry *zip.File) error {
	content, _, err := j.source.read(entry, maxTableBytes)
	if errors.Is(err, errUnreadable) {
		j.result.leaveOut(j.titleOf(entry.Name), reasonUnreadable)
		return nil
	}
	if err != nil {
		return err
	}
	folder := strings.TrimSuffix(strings.TrimSuffix(entry.Name, path.Ext(entry.Name)), "_all")
	db := j.folders[folder]
	if db == nil {
		db = &database{name: j.titleOf(folder + ".csv"), columns: map[string]bool{}, titles: map[string]bool{}}
		j.folders[folder] = db
		j.tables[path.Dir(folder)] = append(j.tables[path.Dir(folder)], db)
	}
	db.readTable(content, &j.tableRoom)
	return nil
}

// markFolders finds the databases whose rows are in a folder of their own.
func (j *job) markFolders(pages []*zip.File) {
	for _, entry := range pages {
		folder := path.Dir(entry.Name)
		if db := j.folders[folder]; db != nil {
			db.hasFolder = true
			continue
		}
		// The folder can be without the ID that the CSV file has.
		for _, db := range j.tables[path.Dir(folder)] {
			if db.name == path.Base(folder) {
				db.hasFolder = true
			}
		}
	}
}

// databaseOf finds the database that a page is a row of. Its pages are in a folder
// with the name of the CSV file, with or without the ID, or beside it when the export
// has no folders.
func (j *job) databaseOf(name, title string) *database {
	folder := path.Dir(name)
	if db := j.folders[folder]; db != nil {
		return db
	}
	base := path.Base(folder)
	for _, db := range j.tables[path.Dir(folder)] {
		if db.name == base && db.hasRow(title) {
			return db
		}
	}
	for _, db := range j.tables[folder] {
		if !db.hasFolder && db.hasRow(title) {
			return db
		}
	}
	return nil
}

func (j *job) addPage(entry *zip.File, seen map[string][sha256.Size]byte) error {
	text, _, reason, err := j.read(entry)
	if err != nil {
		return err
	}
	if reason != "" {
		j.result.leaveOut(j.titleOf(entry.Name), reason)
		return nil
	}
	fileTitle, key := splitName(path.Base(entry.Name))
	title := parsePage(text, fileTitle, nil).title
	db := j.databaseOf(entry.Name, title)
	parsed := parsePage(text, fileTitle, db)
	if db != nil {
		db.pages++
	}
	if db == nil && parsed.body == "" {
		j.result.leaveOut(j.titleOf(entry.Name), reasonEmpty)
		return nil
	}
	textSum := sha256.Sum256([]byte(text))
	if key == "" {
		sum := sha256.Sum256([]byte(path.Base(entry.Name) + "\n" + text))
		key = contentKeyPrefix + hex.EncodeToString(sum[:])[:contentKeyHexDigits]
		j.byPath[entry.Name] = key
	}
	if first, ok := seen[key]; !ok {
		seen[key] = textSum
		j.pages = append(j.pages, pageEntry{file: entry, name: entry.Name, key: key, db: db})
	} else if first != textSum {
		j.result.leaveOut(j.titleOf(entry.Name), reasonDuplicate)
	}
	return nil
}

// read returns the text of a page, or why it cannot become a note.
func (j *job) read(entry *zip.File) (text string, repaired bool, reason string, err error) {
	content, more, err := j.source.read(entry, maxPageBytes)
	switch {
	case errors.Is(err, errUnreadable):
		return "", false, reasonUnreadable, nil
	case err != nil:
		return "", false, "", err
	case more:
		return "", false, reasonTooLong, nil
	case utf8.Valid(content):
		return string(content), false, "", nil
	}
	return strings.ToValidUTF8(string(content), "\ufffd"), true, "", nil
}

// convert turns the pages that are not notes yet into notes, and hands them to add a
// few at a time.
func (j *job) convert(ctx context.Context, newIDs func(int) ([]pgtype.UUID, error), add func([]notes.ImportedNote) error) error {
	ids := make(map[string]pgtype.UUID, len(j.pages))
	var fresh []pageEntry
	for _, page := range j.pages {
		if id, ok := j.existing[page.key]; ok {
			ids[page.key] = id
			j.result.Existing++
		} else {
			fresh = append(fresh, page)
		}
	}
	resolve := func(key string) (pgtype.UUID, bool) {
		id, ok := ids[key]
		if !ok {
			// It may have come with an earlier file.
			id, ok = j.existing[key]
		}
		return id, ok
	}
	// Any ID will do to find the pages that do not fit a note.
	for _, page := range fresh {
		ids[page.key] = pgtype.UUID{Valid: true}
	}
	fresh, err := j.leaveOutUnfit(ctx, fresh, ids, resolve)
	if err != nil {
		return err
	}
	added, err := newIDs(len(fresh))
	if err != nil {
		return err
	}
	for i, page := range fresh {
		ids[page.key] = added[i]
	}
	j.source.left = j.maxText // Every page is read once more.

	var batch []notes.ImportedNote
	size, links := 0, 0
	for _, page := range fresh {
		if err := ctx.Err(); err != nil {
			return err
		}
		note, c, repaired, reason, err := j.note(page, resolve)
		if err != nil {
			return err
		}
		if reason != "" {
			j.result.leaveOut(j.titleOf(page.name), reason)
			continue
		}
		j.result.BrokenLinks += c.broken
		j.result.Images += c.signedImages
		j.result.Files += c.signedFiles
		if repaired {
			j.result.Repaired++
		}
		if links += countLinks(note.Body); links > j.maxLinks {
			return errTooManyLinks
		}
		note.ID = ids[page.key]
		j.result.Notes++
		if page.db != nil {
			j.result.FromDatabases++
		}
		if len(j.result.Titles) < maxTitles {
			j.result.Titles = append(j.result.Titles, note.Title)
		}
		batch = append(batch, note)
		if size += len(note.Body); len(batch) == batchNotes || size > batchBytes {
			if err := add(batch); err != nil {
				return err
			}
			batch, size = batch[:0], 0
		}
	}
	if len(batch) == 0 {
		return nil
	}
	return add(batch)
}

// leaveOutUnfit returns the pages that fit a note, and takes the IDs of the others
// away, so that no link leads to a note that is never made. Without its link a page
// can become longer, so it goes on until no more are left out.
func (j *job) leaveOutUnfit(ctx context.Context, pages []pageEntry, ids map[string]pgtype.UUID, resolve func(string) (pgtype.UUID, bool)) ([]pageEntry, error) {
	for {
		j.source.left = j.maxText
		fit := make([]pageEntry, 0, len(pages))
		for _, page := range pages {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			_, _, _, reason, err := j.note(page, resolve)
			if err != nil {
				return nil, err
			}
			if reason != "" {
				j.result.leaveOut(j.titleOf(page.name), reason)
				delete(ids, page.key)
				continue
			}
			fit = append(fit, page)
		}
		if len(fit) == len(pages) {
			return fit, nil
		}
		pages = fit
	}
}

func countLinks(text string) int {
	count := 0
	for range wikilink.All(text) {
		if count++; count == maxLinksPerNote {
			break
		}
	}
	return count
}

func (j *job) note(entry pageEntry, resolve func(string) (pgtype.UUID, bool)) (note notes.ImportedNote, c *converter, repaired bool, reason string, err error) {
	text, repaired, reason, err := j.read(entry.file)
	if err != nil || reason != "" {
		return note, nil, false, reason, err
	}
	p := parsePage(text, j.titleOf(entry.name), entry.db)
	c = &converter{
		locale: j.locale, dir: path.Dir(entry.name), resolve: resolve,
		keyAt: func(name string) string { return j.byPath[name] },
		has:   func(name string) bool { return j.attachments[name] },
	}
	note.Title = p.title
	note.CreatedAt, note.UpdatedAt = dates(p.properties, j.zone, j.now)
	databaseName := ""
	if entry.db != nil {
		databaseName = entry.db.name
	}
	for i := range p.properties {
		p.properties[i].value = c.value(p.properties[i].value)
	}
	front, ok := frontmatter(entry.key, databaseName, p.properties)
	if !ok {
		// Too much for the frontmatter, so it stays in the text as Notion wrote it.
		front, _ = frontmatter(entry.key, databaseName, nil)
		p.body = written(p.properties) + "\n\n" + p.body
	}
	note.Frontmatter, note.Body = front, c.body(p.body)
	if note.Check() != nil {
		return note, c, repaired, reasonTooLong, nil
	}
	return note, c, repaired, "", nil
}
