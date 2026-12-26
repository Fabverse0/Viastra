package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

// Limits of a file that is read back. They bound the memory of an import. Exports have
// none of them, so they are far above what a person writes in years: 100,000 events
// need about 27 MB.
const (
	maxDataBytes  = 64 << 20
	maxZipEntries = 50_000
	// An export has fewer than 20.
	maxMembers = 64
	maxRows    = 300_000
	// The longest valid row, a note, needs about 1.3 MB when JSON escapes all of it.
	maxRowBytes = 2 << 20
	// A link takes several times as much space in the database as in a text.
	maxLinks    = 100_000
	maxProblems = 100
)

// A ReadError refuses a whole file. Its text is the code sent to the client.
type ReadError string

func (e ReadError) Error() string { return string(e) }

const (
	ErrTooLarge          ReadError = "file_too_large"
	ErrInvalidFile       ReadError = "invalid_file"
	ErrInvalidData       ReadError = "invalid_data"
	ErrUnsupportedFormat ReadError = "unsupported_format"
	// ErrNotEmpty tells that the account already has data of its own.
	ErrNotEmpty ReadError = "account_not_empty"
)

// A Problem is one thing in the file that keeps it from being imported. It says
// where to look and never quotes a value.
type Problem struct {
	Table string `json:"table,omitempty"`
	Row   int    `json:"row,omitempty"` // Counts from 1.
	ID    string `json:"id,omitempty"`
	Field string `json:"field,omitempty"`
	Code  string `json:"code"`
}

// A FieldError is a problem with one column of a row.
type FieldError struct{ Field, Code string }

func (e FieldError) Error() string { return e.Code }

// Invalid is the problem of a column whose value breaks a rule without its own code.
func Invalid(column string) error { return FieldError{column, "invalid_value"} }

// Extract returns the JSON document in an upload, which is an export or only its
// data.json. Nothing is written to disk, so names inside the zip have no effect.
func Extract(upload []byte) ([]byte, error) {
	if !bytes.HasPrefix(upload, []byte("PK\x03\x04")) {
		// Windows editors may add a byte order mark.
		data := bytes.TrimPrefix(upload, []byte("\ufeff"))
		if !bytes.HasPrefix(bytes.TrimLeft(data, " \t\r\n"), []byte("{")) {
			return nil, ErrInvalidFile
		}
		if len(data) > maxDataBytes {
			return nil, ErrTooLarge
		}
		return data, nil
	}
	// Opening a zip reads its whole directory into memory, so the entries are
	// counted by their signature first.
	if bytes.Count(upload, []byte("PK\x01\x02")) > maxZipEntries {
		return nil, ErrTooLarge
	}
	reader, err := zip.NewReader(bytes.NewReader(upload), int64(len(upload)))
	if err != nil {
		return nil, ErrInvalidFile
	}
	var found *zip.File
	for _, file := range reader.File {
		if file.Name != jsonFile {
			continue
		}
		if found != nil {
			return nil, ErrInvalidFile
		}
		found = file
	}
	if found == nil {
		return nil, ErrInvalidFile
	}
	content, err := found.Open()
	if err != nil {
		return nil, ErrInvalidFile
	}
	// The size in the zip is only a claim. What counts is what comes out.
	claimed := int(min(found.UncompressedSize64, maxDataBytes)) //nolint:gosec // At most maxDataBytes.
	out := bytes.NewBuffer(make([]byte, 0, claimed+bytes.MinRead))
	_, err = out.ReadFrom(io.LimitReader(content, maxDataBytes+1))
	data := out.Bytes()
	if len(data) > maxDataBytes {
		return nil, ErrTooLarge
	}
	if err != nil {
		return nil, ErrInvalidFile
	}
	return data, content.Close()
}

// A Write stores the rows that a module has read, once the whole file is known to be
// fine. It returns ErrNotEmpty when the user already has data in one of its tables.
type Write func(ctx context.Context, tx pgx.Tx) error

// Reader is an export on its way back into an account. Each module reads its own
// tables, after the modules whose rows they refer to.
type Reader struct {
	// Zone is the time zone of the profile in the file, or UTC while that is unknown.
	Zone *time.Location

	now     time.Time
	members map[string]member
	counts  map[string]int
	known   map[rowRef]*Facts
	columns *jsonv2.Unmarshalers

	// mask turns the IDs of the file into new ones.
	mask [16]byte

	stopped  func() bool
	links    int
	problems []Problem
	hasMore  bool
}

type member struct {
	value jsontext.Value
	rows  []jsontext.Value // Null when the value is not a list.
}

type rowRef struct {
	kind string
	id   pgtype.UUID
}

// Facts is what the rows of other tables need to know about a row they refer to.
type Facts struct {
	Archived bool

	// Goals and milestones only. The IDs are new ones.
	AchievedAt pgtype.Timestamptz // Null while it gives no achievement.
	Title      string
	AreaID     pgtype.UUID
	GoalID     pgtype.UUID // The goal of a milestone.
}

// Open checks the format and finds the tables. Syntax errors, repeated tables, broken
// UTF-8 and excessive nesting all stop here. Only then does it return problems.
func Open(data []byte, now time.Time) (*Reader, []Problem, error) {
	in := &Reader{
		Zone: time.UTC, now: now, members: map[string]member{}, counts: map[string]int{}, known: map[rowRef]*Facts{},
	}
	in.columns = in.unmarshalers()
	// The first half of a UUIDv7 is its time. Keeping it keeps the order of the rows.
	if _, err := rand.Read(in.mask[8:]); err != nil {
		return nil, nil, err
	}
	in.mask[8] &= 0x3f // The variant stays too.

	if err := in.index(data); err != nil {
		if refused, ok := errors.AsType[ReadError](err); ok {
			return nil, nil, refused
		}
		problem, ok := errors.AsType[memberError](err)
		if !ok {
			problem = memberError(syntaxProblem(err))
		}
		return nil, []Problem{Problem(problem)}, ErrInvalidData
	}
	// Compared as it is written, because decoding a value of any size and shape can take
	// many times its size.
	if string(in.members["format"].value) != `"`+Format+`"` {
		return nil, nil, ErrUnsupportedFormat
	}
	delete(in.members, "format")
	return in, nil, nil
}

// A memberError is a problem with a member that keeps the rest from being read.
type memberError Problem

func (e memberError) Error() string { return e.Code }

func (in *Reader) index(data []byte) error {
	// To find a repeated name, the decoder remembers every name of an object. That takes
	// many times the size of the file when it is one large object, so the names are
	// checked here for the document and in decode for a row, whose size has a limit.
	dec := jsontext.NewDecoder(bytes.NewBuffer(data), jsontext.AllowDuplicateNames(true))
	// The decoder may reuse its buffer, so values are cut from the data itself.
	next := func() (jsontext.Value, error) {
		value, err := dec.ReadValue()
		end := dec.InputOffset()
		return jsontext.Value(data[end-int64(len(value)) : end]), err
	}
	if start, err := dec.ReadToken(); err != nil {
		return err
	} else if start.Kind() != '{' {
		return ErrInvalidFile
	}
	total := 0
	for dec.PeekKind() != '}' {
		token, err := dec.ReadToken()
		if err != nil {
			return err
		}
		name := token.String()
		if _, twice := in.members[name]; twice {
			return memberError{Table: shortName(name), Code: "duplicate_name"}
		}
		if len(in.members) == maxMembers {
			return memberError{Table: shortName(name), Code: "unknown_table"}
		}
		if dec.PeekKind() != '[' {
			value, err := next()
			if err != nil {
				return err
			}
			in.members[name] = member{value: value}
			continue
		}
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		rows := []jsontext.Value{}
		for dec.PeekKind() != ']' {
			row, err := next()
			if err != nil {
				return err
			}
			if total++; total > maxRows {
				return ErrTooLarge
			}
			rows = append(rows, row)
		}
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		in.members[name] = member{rows: rows}
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return errors.New("data after the document")
	}
	return nil
}

func syntaxProblem(err error) Problem {
	problem := Problem{Code: "invalid_json"}
	syntax, ok := errors.AsType[*jsontext.SyntacticError](err)
	if !ok {
		return problem
	}
	at := slices.Collect(syntax.JSONPointer.Tokens())
	if len(at) > 0 {
		problem.Table = shortName(at[0])
	}
	if len(at) > 1 {
		if row, err := strconv.Atoi(at[1]); err == nil {
			problem.Row = row + 1
		} else {
			problem.Field = shortName(at[1])
		}
	}
	if len(at) > 2 {
		problem.Field = shortName(at[2])
	}
	return problem
}

// shortName keeps a name from the file from filling the answer.
func shortName(name string) string {
	if len(name) > 64 {
		return ""
	}
	return name
}

// A Table describes the rows of a table in the file. The columns are the JSON names
// of Row, the same struct that the export writes.
type Table[Row any] struct {
	Name string
	// Kind is what other rows call a row of this table. Empty for a table without IDs.
	Kind string
	// Nullable lists the columns that may be null, and the name of the table itself when
	// it is a single object that may be null.
	Nullable []string
	// Optional is set for a table that is younger than the format. Old files lack it.
	Optional bool
	// Added holds the columns that are younger than the format, each with the JSON
	// value that a row without the column gets.
	Added map[string]string
}

// Read gives each row of a table to check, which returns the row to store or the
// problem with it. Rows with a problem are left out.
func Read[Row, Stored any](in *Reader, table Table[Row], check func(row *Row) (Stored, error)) []Stored {
	found, ok := in.members[table.Name]
	delete(in.members, table.Name)
	in.counts[table.Name] = len(found.rows)
	switch {
	case !ok && !table.Optional:
		in.add(Problem{Table: table.Name, Code: "missing_table"})
	case ok && found.rows == nil:
		in.add(Problem{Table: table.Name, Code: "invalid_table"})
	}
	columns := columnNames[Row]()
	stored := make([]Stored, 0, len(found.rows))
	for i, raw := range found.rows {
		if in.hasMore {
			break // The answer is complete.
		}
		if in.stopped != nil && in.stopped() {
			break
		}
		id, row, err := decode(in, table, columns, raw)
		// Later rows may refer to this one even when it has another problem. That
		// problem is then reported once instead of in every row that refers to it.
		if table.Kind != "" && id.Valid {
			ref := rowRef{table.Kind, id}
			if _, twice := in.known[ref]; twice && err == nil {
				err = FieldError{"id", "duplicate_id"}
			} else if !twice {
				in.known[ref] = nil
			}
		}
		var value Stored
		if err == nil {
			value, err = check(&row)
		}
		if err != nil {
			problem := rowProblem(err)
			problem.Table, problem.Row = table.Name, i+1
			if id.Valid {
				problem.ID = id.String()
			}
			in.add(problem)
			continue
		}
		stored = append(stored, value)
	}
	return stored
}

// ReadObject is Read for a member that is a single object. It reports false when the
// object is null or has a problem.
func ReadObject[Row any](in *Reader, table Table[Row], check func(row *Row) error) (Row, bool) {
	found, ok := in.members[table.Name]
	delete(in.members, table.Name)
	var row Row
	if !ok {
		in.add(Problem{Table: table.Name, Code: "missing_table"})
		return row, false
	}
	if found.value.Kind() == 'n' && slices.Contains(table.Nullable, table.Name) {
		return row, false
	}
	_, row, err := decode(in, table, columnNames[Row](), found.value)
	if err == nil {
		err = check(&row)
	}
	if err != nil {
		problem := rowProblem(err)
		problem.Table = table.Name
		in.add(problem)
		return row, false
	}
	return row, true
}

func columnNames[Row any]() []string {
	var names []string
	for field := range reflect.TypeFor[Row]().Fields() {
		if name := field.Tag.Get("json"); name != "-" {
			names = append(names, name)
		}
	}
	return names
}

// decode insists on every column, because Go would read a missing one, or a null, as
// an empty value.
func decode[Row any](in *Reader, table Table[Row], columns []string, raw jsontext.Value) (id pgtype.UUID, row Row, err error) {
	if raw.Kind() != '{' {
		return id, row, errors.New("invalid_row")
	}
	if len(raw) > maxRowBytes {
		return id, row, errors.New("row_too_large")
	}
	id, kinds, err := columnKinds(raw, columns)
	if err != nil {
		return id, row, err
	}
	for _, column := range columns {
		kind, ok := kinds[column]
		added, optional := table.Added[column]
		switch {
		case !ok && !optional:
			return id, row, FieldError{column, "missing_column"}
		case !ok:
			if err := jsonv2.Unmarshal([]byte(`{"`+column+`":`+added+`}`), &row, jsonv2.WithUnmarshalers(in.columns)); err != nil {
				return id, row, fmt.Errorf("default of %s: %w", column, err)
			}
		case kind == 'n' && !slices.Contains(table.Nullable, column):
			return id, row, FieldError{column, "null_value"}
		}
	}
	return id, row, jsonv2.Unmarshal(raw, &row, jsonv2.WithUnmarshalers(in.columns))
}

// columnKinds finds the ID and the kinds of the values in a row. It remembers no name that
// is not a column, because a row can have very many of those.
func columnKinds(raw jsontext.Value, columns []string) (id pgtype.UUID, kinds map[string]jsontext.Kind, err error) {
	dec := jsontext.NewDecoder(bytes.NewBuffer(raw), jsontext.AllowDuplicateNames(true))
	if _, err := dec.ReadToken(); err != nil {
		return id, nil, err
	}
	var refused error
	kinds = make(map[string]jsontext.Kind, len(columns))
	for dec.PeekKind() != '}' {
		token, err := dec.ReadToken()
		if err != nil {
			return id, nil, err
		}
		name := token.String()
		value, err := dec.ReadValue()
		if err != nil {
			return id, nil, err
		}
		if name == "id" && value.Kind() == '"' {
			id, _ = request.ParseID(strings.Trim(string(value), `"`))
		}
		_, twice := kinds[name]
		switch {
		case refused != nil:
		case !slices.Contains(columns, name):
			refused = FieldError{shortName(name), "unknown_column"}
		case twice:
			refused = FieldError{name, "duplicate_name"}
		default:
			kinds[name] = value.Kind()
		}
	}
	return id, kinds, refused
}

func rowProblem(err error) Problem {
	if field, ok := errors.AsType[FieldError](err); ok {
		return Problem{Field: field.Field, Code: field.Code}
	}
	if semantic, ok := errors.AsType[*jsonv2.SemanticError](err); ok {
		return Problem{Field: firstName(semantic.JSONPointer), Code: "invalid_value"}
	}
	// Inside a value, such as frontmatter.
	if syntax, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		problem := Problem{Field: firstName(syntax.JSONPointer), Code: "invalid_json"}
		if errors.Is(err, jsontext.ErrDuplicateName) {
			problem.Code = "duplicate_name"
		}
		return problem
	}
	// Checks of the modules return errors whose text is a code.
	return Problem{Code: err.Error()}
}

func firstName(at jsontext.Pointer) string {
	for name := range at.Tokens() {
		return shortName(name)
	}
	return ""
}

func (in *Reader) add(problem Problem) {
	if len(in.problems) == maxProblems {
		in.hasMore = true
		return
	}
	in.problems = append(in.problems, problem)
}

// Reject adds a problem with a whole member. The text of the error is its code.
func (in *Reader) Reject(table string, err error) {
	problem := rowProblem(err)
	problem.Table = table
	in.add(problem)
}

// StopWith makes Read leave out the remaining rows once ctx has ended. What was read is
// then incomplete, and so are the problems.
func (in *Reader) StopWith(ctx context.Context) {
	in.stopped = func() bool { return ctx.Err() != nil }
}

// OK reports whether the file has no problem so far.
func (in *Reader) OK() bool { return len(in.problems) == 0 }

// Finish reports the members that no module has read, and returns all problems. There
// can be more of them than are listed.
func (in *Reader) Finish() (problems []Problem, hasMore bool) {
	delete(in.members, "exportedAt")
	names := make([]string, 0, len(in.members))
	for name := range in.members {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		in.add(Problem{Table: shortName(name), Code: "unknown_table"})
	}
	return in.problems, in.hasMore
}

// Counts returns the number of rows for each table that was read.
func (in *Reader) Counts() map[string]int { return in.counts }

// Has reports whether the file has a table that nobody has read yet.
func (in *Reader) Has(table string) bool {
	_, ok := in.members[table]
	return ok
}

// Create counts the rows that a module adds to a table that the file lacks.
func (in *Reader) Create(table string, rows int) { in.counts[table] = rows }

// Now is the time of the import.
func (in *Reader) Now() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: in.now.UTC(), Valid: true}
}

// ID returns the new ID for one of the file. All IDs change, so an import can never
// collide with the rows of another user, nor tell that they exist. The same ID always
// becomes the same new one. Null stays null.
func (in *Reader) ID(id pgtype.UUID) pgtype.UUID {
	if id.Valid {
		for i, bits := range in.mask {
			id.Bytes[i] ^= bits
		}
	}
	return id
}

// Remember stores the facts of a row, by its ID in the file.
func (in *Reader) Remember(kind string, id pgtype.UUID, facts Facts) {
	in.known[rowRef{kind, id}] = &facts
}

// Remembered returns the rows of a kind with their new IDs, in no particular order.
func (in *Reader) Remembered(kind string) iter.Seq2[pgtype.UUID, *Facts] {
	return func(yield func(pgtype.UUID, *Facts) bool) {
		for ref, facts := range in.known {
			if ref.kind == kind && facts != nil && !yield(in.ID(ref.id), facts) {
				return
			}
		}
	}
}

// Refer checks that a reference points to a row of the file and gives it the new ID.
// The facts are nil for a null reference and for a row that has a problem itself.
func (in *Reader) Refer(column, kind string, id *pgtype.UUID) (*Facts, error) {
	if !id.Valid {
		return nil, nil
	}
	facts, ok := in.known[rowRef{kind, *id}]
	if !ok {
		return nil, FieldError{column, "unknown_reference"}
	}
	*id = in.ID(*id)
	return facts, nil
}

// CountLinks counts the links that a row adds to the index. The error is for the row
// that goes over the limit of the file. Rows after it get none, as one is enough.
func (in *Reader) CountLinks(n int) error {
	before := in.links
	in.links += n
	if before <= maxLinks && in.links > maxLinks {
		return errors.New("too_many_links")
	}
	return nil
}

// Text gives the links in the user's own Markdown the new IDs.
func (in *Reader) Text(markdown string) string { return wikilink.MapIDs(markdown, in.ID) }

// LatestDay is the latest date that it can be anywhere. A stored date may be ahead of
// the user's own day, when they have moved to an earlier time zone since.
func (in *Reader) LatestDay() time.Time {
	const earliestZone = 14 * time.Hour
	y, m, d := in.now.UTC().Add(earliestZone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

var plainNumber = regexp.MustCompile(`^[0-9]{1,20}(\.[0-9]{1,20})?$`)

// unmarshalers reads what the marshalers of an export write, and nothing else that
// these types would accept, such as infinity.
func (in *Reader) unmarshalers() *jsonv2.Unmarshalers {
	// All of these times come from the clock of a server, which can be a little ahead.
	earliest, latest := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), in.now.Add(24*time.Hour)
	invalid := errors.New("invalid value")
	text := func(raw []byte) string { return strings.Trim(string(raw), `"`) }
	return jsonv2.JoinUnmarshalers(
		jsonv2.UnmarshalFunc(func(raw []byte, at *pgtype.Timestamptz) error {
			if string(raw) == "null" {
				return nil
			}
			parsed, err := time.Parse(time.RFC3339Nano, text(raw))
			if err != nil || parsed.Before(earliest) || parsed.After(latest) {
				return invalid
			}
			*at = pgtype.Timestamptz{Time: parsed.UTC().Truncate(time.Microsecond), Valid: true}
			return nil
		}),
		jsonv2.UnmarshalFunc(func(raw []byte, date *pgtype.Date) error {
			if string(raw) == "null" {
				return nil
			}
			parsed, err := time.Parse(time.DateOnly, text(raw))
			if err != nil || parsed.Year() < 1 {
				return invalid
			}
			*date = pgtype.Date{Time: parsed, Valid: true}
			return nil
		}),
		jsonv2.UnmarshalFunc(func(raw []byte, clock *pgtype.Time) error {
			if string(raw) == "null" {
				return nil
			}
			at, err := time.Parse("15:04", text(raw))
			if err != nil {
				return invalid
			}
			minutes := int64(at.Hour()*60 + at.Minute())
			*clock = pgtype.Time{Microseconds: minutes * time.Minute.Microseconds(), Valid: true}
			return nil
		}),
		jsonv2.UnmarshalFunc(func(raw []byte, id *pgtype.UUID) error {
			if string(raw) == "null" {
				return nil
			}
			parsed, ok := request.ParseID(text(raw))
			if !ok {
				return invalid
			}
			*id = parsed
			return nil
		}),
		// An exponent could ask for a number with a billion digits.
		jsonv2.UnmarshalFunc(func(raw []byte, number *pgtype.Numeric) error {
			if string(raw) == "null" {
				return nil
			}
			if !plainNumber.Match(raw) {
				return invalid
			}
			return number.Scan(string(raw))
		}),
		// A jsonb column keeps its own text.
		jsonv2.UnmarshalFunc(func(raw []byte, column *[]byte) error {
			*column = bytes.Clone(raw)
			return nil
		}),
	)
}

// TextOrNil returns null as nil.
func TextOrNil(text pgtype.Text) *string {
	if !text.Valid {
		return nil
	}
	return &text.String
}

// ValidPosition bounds a stored position. The next one is the highest plus one, which
// must not overflow.
func ValidPosition(position int32) bool { return position >= 1 && position <= 1_000_000 }
