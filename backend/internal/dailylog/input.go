package dailylog

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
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
	errStaleEdit        logError = "stale_edit"
)

type patchInput struct {
	Mood              request.Nullable[int16]     `json:"mood"`
	MoodTags          request.Field[[]string]     `json:"moodTags"`
	Note              request.Field[string]       `json:"note"`
	Gratitude         request.Field[string]       `json:"gratitude"`
	ExpectedUpdatedAt request.Nullable[time.Time] `json:"expectedUpdatedAt"`
}

func (in patchInput) empty() bool {
	return !in.Mood.Set && !in.MoodTags.Set && !in.Note.Set && !in.Gratitude.Set
}

// params validates the sent fields. Unsent ones hold the values of a new row,
// and their false Set flags keep an existing row as it is.
func (in patchInput) params() (dailylogdb.UpsertLogParams, error) {
	params := dailylogdb.UpsertLogParams{
		MoodTags:     []string{},
		Note:         in.Note.Value,
		Gratitude:    in.Gratitude.Value,
		SetMood:      in.Mood.Set,
		SetMoodTags:  in.MoodTags.Set,
		SetNote:      in.Note.Set,
		SetGratitude: in.Gratitude.Set,
	}
	if mood := in.Mood.Value; mood != nil {
		if *mood < 1 || *mood > 5 {
			return params, errInvalidMood
		}
		params.Mood = pgtype.Int2{Int16: *mood, Valid: true}
	}
	if in.MoodTags.Set {
		tags, err := cleanTags(in.MoodTags.Value)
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
		tag, ok := request.SingleLine(value, maxTagLength)
		if !ok {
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
