package summaries

import "github.com/Fabverse0/viastra/backend/internal/manifesting"

// ShortAffirmation returns the affirmation when Short is that affirmation, and nil
// when Short is about something else. Only what a sender showed has had its turn.
func (m Morning) ShortAffirmation() *manifesting.Affirmation {
	line := affirmationLine(m.Data)
	if line == "" || m.Short != truncate(line, maxShortUnits) {
		return nil
	}
	return m.Data.Affirmation
}
