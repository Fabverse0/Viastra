package gate

import "github.com/Fabverse0/viastra/backend/internal/links"

// closeTexts takes every text out of visible that links to something that is not in it.
// A link holds the title of its target, and the words around it often say the rest. This
// goes on from text to text, because a link to a closed note names that note.
func closeTexts(visible map[string]set, targets map[links.End][]links.End) {
	open := func(item links.End) bool { return visible[item.Type][item.ID] }
	sources := make(map[links.End][]links.End)
	var closed []links.End
	for source, ends := range targets {
		// With this many, the text may hold links that were not kept.
		isClosed := len(ends) >= links.MaxTargets
		for _, target := range ends {
			sources[target] = append(sources[target], source)
			isClosed = isClosed || !open(target)
		}
		if isClosed {
			closed = append(closed, source)
		}
	}
	for len(closed) > 0 {
		text := closed[len(closed)-1]
		closed = closed[:len(closed)-1]
		if !open(text) {
			continue // Its sources were closed with it, or from the start.
		}
		delete(visible[text.Type], text.ID)
		closed = append(closed, sources[text]...)
	}
}
