package dailylog

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
)

const (
	maxTags            = 10
	maxTagLength       = 30
	maxNoteLength      = 20_000
	maxGratitudeLength = 5_000
)

// A logError is a refused request. Its text is the code sent to the client.
type logError string

func (e logError) Error() string { return string(e) }

const (
	errInvalidMood      logError = "invalid_mood"
	errInvalidMoodTags  logError = "invalid_mood_tags"
	errInvalidNote      logError = "invalid_note"
	errInvalidGratitude logError = "invalid_gratitude"
	errDateInFuture     logError = "date_in_future"
	errInvalidRange     logError = "invalid_range"
)

// A field distinguishes omission from an explicit zero value and rejects null.
type field[T any] struct {
	value T
	set   bool
}

func (f *field[T]) UnmarshalJSON(data []byte) error {
	var value *T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value == nil {
		return errors.New("field must not be null")
	}
	*f = field[T]{value: *value, set: true}
	return nil
}

// A nullableField also accepts null, which clears the stored value.
type nullableField[T any] struct {
	value *T
	set   bool
}

func (f *nullableField[T]) UnmarshalJSON(data []byte) error {
	f.set = true
	return json.Unmarshal(data, &f.value)
}

type patchInput struct {
	Mood      nullableField[int16] `json:"mood"`
	MoodTags  field[[]string]      `json:"moodTags"`
	Note      field[string]        `json:"note"`
	Gratitude field[string]        `json:"gratitude"`
}

func (in patchInput) empty() bool {
	return !in.Mood.set && !in.MoodTags.set && !in.Note.set && !in.Gratitude.set
}

// params validates the sent fields. Unsent ones hold the values of a new row,
// and their false Set flags keep an existing row as it is.
func (in patchInput) params() (dailylogdb.UpsertLogParams, error) {
	params := dailylogdb.UpsertLogParams{
		MoodTags:     []string{},
		Note:         in.Note.value,
		Gratitude:    in.Gratitude.value,
		SetMood:      in.Mood.set,
		SetMoodTags:  in.MoodTags.set,
		SetNote:      in.Note.set,
		SetGratitude: in.Gratitude.set,
	}
	if mood := in.Mood.value; mood != nil {
		if *mood < 1 || *mood > 5 {
			return params, errInvalidMood
		}
		params.Mood = pgtype.Int2{Int16: *mood, Valid: true}
	}
	if in.MoodTags.set {
		tags, err := cleanTags(in.MoodTags.value)
		if err != nil {
			return params, err
		}
		params.MoodTags = tags
	}
	if !validText(params.Note, maxNoteLength) {
		return params, errInvalidNote
	}
	if !validText(params.Gratitude, maxGratitudeLength) {
		return params, errInvalidGratitude
	}
	return params, nil
}

// cleanTags trims tags and keeps the first spelling of each, ignoring case.
func cleanTags(raw []string) ([]string, error) {
	tags := make([]string, 0, maxTags)
	for _, value := range raw {
		tag := strings.TrimSpace(value)
		if tag == "" || utf8.RuneCountInString(tag) > maxTagLength || strings.ContainsFunc(value, unicode.IsControl) {
			return nil, errInvalidMoodTags
		}
		if slices.ContainsFunc(tags, func(kept string) bool { return strings.EqualFold(kept, tag) }) {
			continue
		}
		if len(tags) == maxTags {
			return nil, errInvalidMoodTags
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// validText leaves Markdown whitespace alone. PostgreSQL cannot store NUL.
func validText(text string, limit int) bool {
	return utf8.RuneCountInString(text) <= limit && !strings.ContainsRune(text, 0)
}
