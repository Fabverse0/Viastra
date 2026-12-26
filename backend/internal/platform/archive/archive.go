// Package archive builds a data export: a zip with one JSON document that holds
// everything, and a folder of Markdown files that opens as an Obsidian vault. Reader
// takes the JSON document apart again for an import.
//
// Each module writes its own rows. Everything goes to temporary files as it is
// read, so the size of an export is not limited by memory.
package archive

import (
	"archive/zip"
	"bufio"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

const (
	// Format names the JSON document and its version. A change that would break
	// a reader of the old one needs a new version.
	Format = "viastra-export/v1"

	jsonFile     = "data.json"
	markdownRoot = "markdown/"
)

// Archive is one export in the making. Close must always be called.
type Archive struct {
	loc *time.Location
	at  time.Time

	zipFile *os.File
	zip     *zip.Writer

	// A zip takes one file at a time. The JSON document therefore waits in its
	// own file, so a module can write its rows and its Markdown in one pass.
	jsonFile *os.File
	json     *bufio.Writer
	names    map[string]bool
	inTable  bool
	tableLen int

	paths map[string]bool
	rows  map[pgtype.UUID]reference

	// Set for an archive without a zip and a JSON document, see NewMarkdown.
	target    Target
	selection Selection
}

// A Target receives the Markdown files instead of a zip. A writer is valid until
// the next file starts.
type Target interface {
	Create(path string) (io.Writer, error)
}

// A Selection leaves parts of the Markdown out. The zero value keeps everything.
type Selection struct {
	// Keep reports whether the file at a path without ".md" is wanted. Nil wants all.
	Keep func(path string) bool
	// NoMood and NoLogText leave the mood, or the written text, out of the daily logs.
	NoMood, NoLogText bool
}

// NewMarkdown starts an export of only the Markdown files. It needs no Close and
// no Finish, and writes nothing to disk.
func NewMarkdown(loc *time.Location, target Target, selection Selection) *Archive {
	return &Archive{
		loc: loc, json: bufio.NewWriter(io.Discard), names: map[string]bool{}, paths: map[string]bool{},
		rows: map[pgtype.UUID]reference{}, target: target, selection: selection,
	}
}

// Selection returns what the Markdown leaves out.
func (a *Archive) Selection() Selection { return a.selection }

func (a *Archive) keeps(path string) bool { return a.selection.Keep == nil || a.selection.Keep(path) }

// A reference is where another module's row is found in the Markdown.
type reference struct{ path, title string }

// New starts an export made at the given time. Markdown shows times in loc.
func New(at time.Time, loc *time.Location) (*Archive, error) {
	a := &Archive{loc: loc, at: at, names: map[string]bool{}, paths: map[string]bool{}, rows: map[pgtype.UUID]reference{}}
	var err error
	if a.zipFile, err = tempFile(); err != nil {
		return nil, err
	}
	if a.jsonFile, err = tempFile(); err != nil {
		return nil, errors.Join(err, a.Close())
	}
	a.zip = zip.NewWriter(a.zipFile)
	a.json = bufio.NewWriter(a.jsonFile)
	err = a.Value("format", Format)
	if err == nil {
		err = a.Value("exportedAt", at.UTC())
	}
	if err != nil {
		return nil, errors.Join(err, a.Close())
	}
	return a, nil
}

func tempFile() (*os.File, error) {
	file, err := os.CreateTemp("", "viastra-export-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary file: %w", err)
	}
	// Where the system allows it, the file loses its name right away. Then even
	// a killed server leaves no personal data behind. Windows refuses, so Close
	// removes the file again.
	_ = os.Remove(file.Name())
	return file, nil
}

// Close deletes the temporary files. It may be called more than once.
func (a *Archive) Close() error {
	var errs []error
	for _, file := range []*os.File{a.zipFile, a.jsonFile} {
		if file == nil {
			continue
		}
		if err := file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			errs = append(errs, err)
		}
		if err := os.Remove(file.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// columns writes database types that have no JSON form of their own, or one that
// depends on the server's time zone.
var columns = jsonv2.WithMarshalers(jsonv2.JoinMarshalers(
	jsonv2.MarshalFunc(func(at pgtype.Timestamptz) ([]byte, error) {
		at.Time = at.Time.UTC()
		return at.MarshalJSON()
	}),
	jsonv2.MarshalFunc(func(clock pgtype.Time) ([]byte, error) {
		if !clock.Valid {
			return []byte("null"), nil
		}
		at := time.Time{}.Add(time.Duration(clock.Microseconds) * time.Microsecond)
		return []byte(at.Format(`"15:04"`)), nil
	}),
	// A jsonb column arrives as its own text.
	jsonv2.MarshalFunc(func(raw []byte) ([]byte, error) { return raw, nil }),
))

// write encodes a value on one line. Indenting it would let the user's own JSON
// grow with the square of its depth.
func (a *Archive) write(value any) error {
	return jsonv2.MarshalWrite(a.json, value, columns, jsontext.SpaceAfterColon(true), jsontext.SpaceAfterComma(true))
}

// Value adds a member with a single value to the JSON document.
func (a *Archive) Value(name string, value any) error {
	if err := a.member(name); err != nil {
		return err
	}
	return a.write(value)
}

// Table adds a member with a list of rows, which the next calls of Row fill.
// The name is the table's name in camel case, and so is each key in a row.
func (a *Archive) Table(name string) error {
	if err := a.member(name); err != nil {
		return err
	}
	a.inTable, a.tableLen = true, 0
	return a.json.WriteByte('[')
}

// Row adds a row to the table that was started last.
func (a *Archive) Row(row any) error {
	if !a.inTable {
		return errors.New("archive: row outside a table")
	}
	separator := ",\n    "
	if a.tableLen == 0 {
		separator = "\n    "
	}
	a.tableLen++
	if _, err := a.json.WriteString(separator); err != nil {
		return err
	}
	return a.write(row)
}

// Rows adds a whole table.
func Rows[Row, Stored any](a *Archive, name string, rows []Stored, export func(Stored) Row) error {
	if err := a.Table(name); err != nil {
		return err
	}
	for _, row := range rows {
		if err := a.Row(export(row)); err != nil {
			return err
		}
	}
	return nil
}

// member ends the open table, if any, and starts the next member.
func (a *Archive) member(name string) error {
	if a.names[name] {
		return fmt.Errorf("archive: %q is written twice", name)
	}
	if err := a.endTable(); err != nil {
		return err
	}
	separator := ",\n  "
	if len(a.names) == 0 {
		separator = "{\n  "
	}
	a.names[name] = true
	if _, err := a.json.WriteString(separator); err != nil {
		return err
	}
	if err := a.write(name); err != nil {
		return err
	}
	_, err := a.json.WriteString(": ")
	return err
}

func (a *Archive) endTable() error {
	if !a.inTable {
		return nil
	}
	a.inTable = false
	end := "]"
	if a.tableLen > 0 {
		end = "\n  ]"
	}
	_, err := a.json.WriteString(end)
	return err
}

// Create starts the Markdown file at a path from Path. The writer is valid until
// the next file starts.
func (a *Archive) Create(path string, modified pgtype.Timestamptz) (io.Writer, error) {
	at := a.at
	if modified.Valid {
		at = modified.Time
	}
	if a.target != nil {
		if !a.keeps(path) {
			return io.Discard, nil
		}
		return a.target.Create(path + ".md")
	}
	return a.create(markdownRoot+path+".md", at)
}

func (a *Archive) create(name string, modified time.Time) (io.Writer, error) {
	return a.zip.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified.UTC()})
}

// WriteFile adds a complete Markdown file.
func (a *Archive) WriteFile(path string, modified pgtype.Timestamptz, content []byte) error {
	w, err := a.Create(path, modified)
	if err != nil {
		return err
	}
	_, err = w.Write(content)
	return err
}

// Finish completes the zip and returns it with its size. The reader is valid
// until Close.
func (a *Archive) Finish(readme string) (io.Reader, int64, error) {
	if err := a.endTable(); err != nil {
		return nil, 0, err
	}
	if _, err := a.json.WriteString("\n}\n"); err != nil {
		return nil, 0, err
	}
	if err := a.json.Flush(); err != nil {
		return nil, 0, err
	}
	if _, err := a.jsonFile.Seek(0, io.SeekStart); err != nil {
		return nil, 0, err
	}
	w, err := a.create(jsonFile, a.at)
	if err != nil {
		return nil, 0, err
	}
	if _, err := io.Copy(w, a.jsonFile); err != nil {
		return nil, 0, err
	}
	if w, err = a.create("README.md", a.at); err != nil {
		return nil, 0, err
	}
	if _, err := io.WriteString(w, readme); err != nil {
		return nil, 0, err
	}
	if err := a.zip.Close(); err != nil {
		return nil, 0, err
	}
	size, err := a.zipFile.Seek(0, io.SeekCurrent)
	if err != nil {
		return nil, 0, err
	}
	_, err = a.zipFile.Seek(0, io.SeekStart)
	return a.zipFile, size, err
}

// Remember records a row, so that the modules that come later can refer to it.
// The path is empty for a row without a file.
func (a *Archive) Remember(id pgtype.UUID, path, title string) {
	a.rows[id] = reference{path: path, title: title}
}

// Title returns the title of a remembered row, or its ID when it is not known.
func (a *Archive) Title(id pgtype.UUID) string {
	if row, ok := a.rows[id]; ok {
		return row.title
	}
	return id.String()
}

// Link returns Markdown that shows the title of a remembered row and, when the
// row has a file, opens that file in Obsidian.
func (a *Archive) Link(id pgtype.UUID) string {
	if path := a.rows[id].path; path != "" && a.keeps(path) {
		return "[[" + path + "|" + wikilink.Label(a.Title(id)) + "]]"
	}
	return Inline(a.Title(id))
}

// FilePath returns the path of a remembered row. It is empty for a row without a file.
func (a *Archive) FilePath(id pgtype.UUID) string { return a.rows[id].path }

// ResolveLinks makes the links in the user's own Markdown open the files of the
// remembered rows in Obsidian. All other text stays as it is, and so does a link to
// a row without a file.
func (a *Archive) ResolveLinks(markdown string) string {
	return wikilink.Replace(markdown, func(link wikilink.Link) (path, title string, ok bool) {
		row := a.rows[link.ID]
		return row.path, row.title, row.path != "" && a.keeps(row.path)
	})
}

// Time writes an instant in the user's time zone. It returns nil for null.
func (a *Archive) Time(at pgtype.Timestamptz) *string {
	if !at.Valid {
		return nil
	}
	text := at.Time.In(a.loc).Format(time.RFC3339)
	return &text
}

// ShortTime is Time for a line of text. It must not be null.
func (a *Archive) ShortTime(at pgtype.Timestamptz) string {
	return at.Time.In(a.loc).Format("2006-01-02 15:04")
}

// Date writes a date as YYYY-MM-DD. It returns nil for null.
func Date(date pgtype.Date) *string {
	if !date.Valid {
		return nil
	}
	text := date.Time.Format(time.DateOnly)
	return &text
}

// PageSize bounds how many rows are in memory at once. The longest rows, notes,
// hold up to about 200 KB.
const PageSize = 200

// Pages reads a large table one page at a time. fetch gets the last row of the
// previous page, which is the zero value for the first page.
func Pages[Row any](fetch func(last Row) ([]Row, error)) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		var last Row
		for {
			page, err := fetch(last)
			if err != nil {
				yield(last, err)
				return
			}
			for _, row := range page {
				if !yield(row, nil) {
					return
				}
			}
			if len(page) < PageSize {
				return
			}
			last = page[len(page)-1]
		}
	}
}
