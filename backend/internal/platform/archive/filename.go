package archive

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

const (
	// Bytes. With the suffix and extension it stays far below the 255 of Linux
	// and leaves room for the folders in the 260 characters of a Windows path.
	maxNameBytes = 120
	untitled     = "untitled"
)

// Path returns a file path in a folder of the vault, named after title. When
// another file has that name, part of the ID is added. Rows must come in the
// order they were created, so that a new row never renames an older file.
func (a *Archive) Path(folder, title string, id pgtype.UUID) string {
	base := folder + "/" + fileName(title)
	// The end of a UUIDv7 is random. Its start is only the time.
	hex := id.String()
	hex = hex[len(hex)-8:]
	path := base
	for n := 1; ; n++ {
		// macOS and Windows ignore case, and macOS also how an accent is encoded.
		key := norm.NFC.String(cases.Fold().String(norm.NFC.String(path)))
		if !a.paths[key] {
			a.paths[key] = true
			return path
		}
		path = base + " (" + hex + ")"
		if n > 1 {
			path = fmt.Sprintf("%s (%s %d)", base, hex, n)
		}
	}
}

// Folder returns the folder for the files of a table. Archived rows get their
// own, so that they are recognisable without opening them.
func Folder(name string, archivedAt pgtype.Timestamptz) string {
	if archivedAt.Valid {
		return name + "/archived"
	}
	return name
}

// SafeName reports whether a name can be used for a file or folder as it is.
func SafeName(name string) bool { return fileName(name) == name }

// fileName turns any title into a name that Windows, macOS and Linux accept and
// that an Obsidian link can hold.
func fileName(title string) string {
	name := strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		// The last four mean something inside an Obsidian link.
		case strings.ContainsRune(`<>:"/\|?*`+`#^[]`, r):
			return '-'
		case !unicode.IsGraphic(r):
			return -1 // Such as characters that reverse the text direction.
		}
		return r
	}, norm.NFC.String(title))
	name = strings.Join(strings.Fields(name), " ")
	if len(name) > maxNameBytes {
		end := maxNameBytes
		for !utf8.RuneStart(name[end]) {
			end--
		}
		name = name[:end]
	}
	// Windows drops dots and spaces at the end. A dot at the start hides a file.
	name = strings.Trim(name, " .")
	if name == "" {
		return untitled
	}
	if reservedName(name) {
		return "_" + name
	}
	return name
}

// reservedName reports whether Windows takes the name for a device, with or
// without an extension.
func reservedName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	number, ok := strings.CutPrefix(base, "COM")
	if !ok {
		number, ok = strings.CutPrefix(base, "LPT")
	}
	return ok && utf8.RuneCountInString(number) == 1 && strings.Contains("0123456789¹²³", number)
}
