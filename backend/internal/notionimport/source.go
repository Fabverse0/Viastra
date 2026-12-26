package notionimport

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// A fileError refuses a whole file. Its text is the code sent to the client.
type fileError string

func (e fileError) Error() string { return string(e) }

const (
	errTooLarge     fileError = "file_too_large"
	errInvalidFile  fileError = "invalid_file"
	errNoPages      fileError = "unsupported_format"
	errTooManyLinks fileError = "too_many_links"
)

// limits bound the memory, the disk and the time of an import. The sizes in a zip are
// only claims, so what counts is what comes out.
type limits struct {
	upload int64 // The file as it is sent.
	parts  int64 // The zips inside it together, which go to disk.
	text   int64 // All pages and tables together. Only one is in memory at a time.
	// An entry of a zip takes a few hundred bytes of memory, however small it is.
	entries int
	links   int
}

var defaultLimits = limits{upload: 100 << 20, parts: 100 << 20, text: 256 << 20, entries: 50_000, links: 100_000}

const (
	// Longer pages do not fit a note. The rest leaves room for what Viastra leaves out.
	maxPageBytes  = maxBodyBytes + 64<<10
	maxTableBytes = 8 << 20
)

// A source is an export whose entries can be read one by one.
type source struct {
	entries []*zip.File
	// disk holds the zips inside, one after the other. A file for each would let a small
	// upload of many tiny zips open any number of files.
	disk    *os.File
	written int64
	left    int64 // How much more text may be read.
}

func (s *source) close() {
	if s.disk != nil {
		_ = s.disk.Close()
		_ = os.Remove(s.disk.Name())
	}
}

// openSource opens a zip. Notion puts the zips of a large export, and these days also
// of a small one, inside another zip.
func openSource(file io.ReaderAt, size int64, max limits) (*source, error) {
	entries := max.entries
	outer, err := openZip(file, size, &entries)
	if err != nil {
		return nil, err
	}
	src := &source{left: max.text}
	var parts []*zip.File
	for _, entry := range outer.File {
		switch strings.ToLower(path.Ext(entry.Name)) {
		case ".md", ".csv", ".html":
			// A zip beside pages is a file that someone put in Notion.
			src.entries = outer.File
			return src, nil
		case ".zip":
			if !strings.Contains(entry.Name, "/") {
				parts = append(parts, entry)
			}
		}
	}
	left := max.parts
	for _, entry := range parts {
		if err := src.openPart(entry, &left, &entries); err != nil {
			src.close()
			return nil, err
		}
	}
	return src, nil
}

func (s *source) openPart(entry *zip.File, left *int64, entries *int) error {
	content, err := entry.Open()
	if err != nil {
		return errInvalidFile
	}
	defer func() { _ = content.Close() }()
	if s.disk == nil {
		if s.disk, err = os.CreateTemp("", "viastra-notion-*"); err != nil {
			return err
		}
	}
	size, err := io.Copy(s.disk, io.LimitReader(content, *left+1))
	if size > *left {
		return errTooLarge
	}
	if err != nil {
		if _, onDisk := errors.AsType[*fs.PathError](err); onDisk {
			return err
		}
		return errInvalidFile
	}
	*left -= size
	start := s.written
	s.written += size
	part, err := openZip(io.NewSectionReader(s.disk, start, size), size, entries)
	if err != nil {
		return err
	}
	s.entries = append(s.entries, part.File...)
	return nil
}

// openZip reads the directory of a zip. That puts all of it in memory, so the entries
// are counted by their signature first.
func openZip(file io.ReaderAt, size int64, entries *int) (*zip.Reader, error) {
	found, err := countSignatures(io.NewSectionReader(file, 0, size), *entries)
	if err != nil {
		return nil, err
	}
	if found > *entries {
		return nil, errTooLarge
	}
	// Names that lead out of a folder are checked per entry.
	reader, err := zip.NewReader(file, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, errInvalidFile
	}
	// Not what was found: the directory of a stored zip inside is found as well.
	*entries -= len(reader.File)
	return reader, nil
}

// countSignatures counts the entries in the directory of a zip, up to one above max.
func countSignatures(file io.Reader, max int) (int, error) {
	signature := []byte("PK\x01\x02")
	buffer := make([]byte, 64<<10)
	count, kept := 0, 0
	for {
		n, err := file.Read(buffer[kept:])
		window := buffer[:kept+n]
		if count += bytes.Count(window, signature); count > max {
			return count, nil
		}
		// A signature can start in one read and end in the next.
		tail := min(len(window), len(signature)-1)
		kept = copy(buffer, window[len(window)-tail:])
		if errors.Is(err, io.EOF) {
			return count, nil
		}
		if err != nil {
			return 0, err
		}
	}
}

var errUnreadable = errors.New("unreadable entry")

// read returns the start of an entry, up to max bytes, and whether there is more.
func (s *source) read(entry *zip.File, max int64) (content []byte, more bool, err error) {
	in, err := entry.Open()
	if err != nil {
		return nil, false, errUnreadable
	}
	defer func() { _ = in.Close() }()
	content, err = io.ReadAll(io.LimitReader(in, max+1))
	if s.left -= int64(len(content)); s.left < 0 {
		return nil, false, errTooLarge
	}
	if err != nil {
		return nil, false, errUnreadable
	}
	if int64(len(content)) > max {
		return content[:max], true, nil
	}
	return content, false, nil
}

// isUnsafe reports an entry that is not an ordinary file inside the export. Nothing is
// written under its name, but no export of Notion has one.
func isUnsafe(entry *zip.File) bool {
	name := entry.Name
	return !entry.Mode().IsRegular() || strings.ContainsAny(name, "\\\x00") ||
		!fs.ValidPath(strings.ToValidUTF8(name, "_"))
}

// isNoise reports an entry that the operating system or Notion adds by itself.
func isNoise(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(base, "._") || base == ".DS_Store" ||
		base == "index.html" && strings.Count(name, "/") <= 1
}

// hasRow tells whether a page can be a row. A row without a title is called Untitled.
func (d *database) hasRow(title string) bool {
	return d.titles[title] || d.titles[""] && title == untitledText.EN
}

// readTable adds the columns and titles of a CSV file to a database. What follows a
// mistake in the file is left out. They stay in memory, so no more than room are kept,
// which is shared by all tables. A row beyond it is read as an ordinary page.
func (d *database) readTable(content []byte, room *int) {
	table := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(content, []byte("\ufeff"))))
	table.LazyQuotes, table.FieldsPerRecord, table.ReuseRecord = true, -1, true
	keep := func(set map[string]bool, text string) {
		if !set[text] && *room > 0 {
			*room--
			set[strings.Clone(text)] = true
		}
	}
	for first := true; ; first = false {
		record, err := table.Read()
		if err != nil {
			return
		}
		if first {
			for _, column := range record {
				if len(column) <= maxNameBytes {
					keep(d.columns, column)
				}
			}
		} else {
			keep(d.titles, clipTitle(cleanLine(record[0])))
		}
	}
}
