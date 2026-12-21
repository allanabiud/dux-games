package compat

import (
	"encoding/csv"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/allanabiud/dux-games/core/internal/library"
)

const (
	gogStore     = "gog"
	noStore      = "none"
	gogInfoAbove = 3
)

// Fixes is what umu knows a game as. Proton builds come with the list and with the fixes.
type Fixes struct {
	Title string `json:"title"`
	ID    string `json:"id"`
	Store string `json:"store"`
	// Found is false for games that are listed without a fix of their own.
	Found bool `json:"found"`
}

type knownGame struct{ title, store, codename, id string }

// Fixes goes by GOG's number for the game, or by a title that only one game has.
func (f *Finder) Fixes(g library.Game) (fixes Fixes, proton bool) {
	runner := g.Runner
	if runner == "" {
		runner = f.Default(f.List())
	}
	if runner == Wine || !isProton(runner) {
		return Fixes{}, false
	}
	dir := filepath.Join(runner, "protonfixes")
	var rows []knownGame
	numbers, title := gogNumbers(g.Exec), plainTitle(g.Name)
	for _, row := range readList(filepath.Join(dir, "umu-database.csv")) {
		switch {
		case row.store == gogStore && numbers[row.codename]:
			return row.fixes(dir), true
		case title != "" && plainTitle(row.title) == title:
			rows = append(rows, row)
		}
	}
	for _, row := range rows {
		if row.id != rows[0].id {
			return Fixes{}, true
		}
		if next := row.fixes(dir); fixes.ID == "" || next.Found && !fixes.Found {
			fixes = next
		}
	}
	return fixes, true
}

func (l knownGame) fixes(dir string) Fixes {
	fixes := Fixes{Title: l.title, ID: l.id, Store: l.store}
	folder := l.store
	if l.store == noStore {
		fixes.Store, folder = "", "umu"
	}
	_, err := os.Stat(filepath.Join(dir, "gamefixes-"+folder, l.id+".py"))
	fixes.Found = err == nil
	return fixes
}

// UseFixes leaves games alone whose variables already say what umu should take them for.
func (f *Finder) UseFixes(g *library.Game) {
	if _, set := g.Env["GAMEID"]; set || g.NoFixes {
		return
	}
	fixes, _ := f.Fixes(*g)
	if fixes.ID == "" {
		return
	}
	env := map[string]string{"GAMEID": fixes.ID}
	if fixes.Store != "" {
		env["STORE"] = fixes.Store
	}
	for key, value := range g.Env {
		env[key] = value
	}
	g.Env = env
}

func readList(path string) []knownGame {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord, reader.LazyQuotes = -1, true
	var rows []knownGame
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return rows
		}
		var bad *csv.ParseError
		if err != nil && !errors.As(err, &bad) {
			return rows
		}
		if err == nil && len(row) > 3 && strings.HasPrefix(row[3], "umu-") && !strings.Contains(row[3], "/") {
			rows = append(rows, knownGame{row[0], row[1], row[2], row[3]})
		}
	}
}

// gogNumbers reads them off the names of the files GOG puts into the game's folder.
func gogNumbers(exec string) map[string]bool {
	numbers := map[string]bool{}
	dir := filepath.Dir(exec)
	for range gogInfoAbove {
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			number, ok := strings.CutPrefix(strings.ToLower(entry.Name()), "goggame-")
			if number, isInfo := strings.CutSuffix(number, ".info"); ok && isInfo {
				numbers[number] = true
			}
		}
		if len(numbers) > 0 {
			break
		}
		dir = filepath.Dir(dir)
	}
	return numbers
}

func plainTitle(title string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, title)
}
