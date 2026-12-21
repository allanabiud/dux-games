package library

import (
	"errors"
	"slices"
	"strings"
)

const longestCollection = 60

// SetCollections replaces the ones a game is in. A collection is only there while a game is in it.
func (l *Library) SetCollections(id string, names []string) error {
	return l.change(func(games []Game) ([]Game, error) {
		i := slices.IndexFunc(games, func(g Game) bool { return g.ID == id })
		if i < 0 {
			return nil, ErrNotFound
		}
		clean := []string{}
		for _, name := range names {
			name, err := collectionName(games, name)
			if err != nil {
				return nil, err
			}
			clean = appendNew(clean, name)
		}
		games[i].Collections = clean
		return games, nil
	})
}

// RenameCollection joins two collections when the new name is taken, and takes one apart when it is empty.
func (l *Library) RenameCollection(from, to string) error {
	return l.change(func(games []Game) ([]Game, error) {
		if to != "" && !strings.EqualFold(from, strings.TrimSpace(to)) {
			name, err := collectionName(games, to)
			if err != nil {
				return nil, err
			}
			to = name
		}
		to = strings.TrimSpace(to)
		for i, game := range games {
			if !slices.Contains(game.Collections, from) {
				continue
			}
			next := []string{}
			for _, name := range game.Collections {
				if name == from {
					name = to
				}
				if name != "" {
					next = appendNew(next, name)
				}
			}
			games[i].Collections = next
		}
		return games, nil
	})
}

// collectionName keeps "rpg" from becoming another collection next to "RPG".
func collectionName(games []Game, name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", errors.New("a collection needs a name")
	case len([]rune(name)) > longestCollection:
		return "", errors.New("the name of the collection is too long")
	}
	for _, game := range games {
		for _, known := range game.Collections {
			if strings.EqualFold(known, name) {
				return known, nil
			}
		}
	}
	return name, nil
}

func appendNew(names []string, name string) []string {
	if slices.Contains(names, name) {
		return names
	}
	return append(names, name)
}
