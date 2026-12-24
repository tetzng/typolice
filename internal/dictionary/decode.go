// Package dictionary reads typolice dictionaries.
package dictionary

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Decode validates a single UTF-8 JSON dictionary.
func Decode(data []byte) (map[string][]string, error) {
	return decode(data, nil)
}

func decode(data []byte, budget *Budget) (map[string][]string, error) {
	for i := 0; i < len(data); {
		r, n := utf8.DecodeRune(data[i:])
		if r == utf8.RuneError && n == 1 {
			return nil, fmt.Errorf("byte %d: invalid UTF-8", i+1)
		}
		i += n
	}

	const whitespace = " \r\n\t"
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("byte %d: expected a JSON object", len(data)-len(bytes.TrimLeft(data, whitespace))+1)
	}

	dict := make(map[string][]string)
	owners := make(map[string]int)
	for entry := 1; ; entry++ {
		token, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("byte %d: expected a preferred form or end of object", dec.InputOffset()+1)
		}
		if token == json.Delim('}') {
			break
		}
		preferred, ok := token.(string)
		if !ok || strings.TrimSpace(preferred) == "" {
			return nil, fmt.Errorf("entry %d: expected a nonblank preferred form", entry)
		}
		if _, exists := dict[preferred]; exists {
			return nil, fmt.Errorf("entry %d: duplicate preferred form", entry)
		}

		var aliases []string
		if err := dec.Decode(&aliases); err != nil || len(aliases) == 0 {
			return nil, fmt.Errorf("entry %d: expected a nonempty array of strings", entry)
		}
		for i, alias := range aliases {
			switch owner := owners[alias]; {
			case strings.TrimSpace(alias) == "":
				return nil, fmt.Errorf("entry %d, alias %d: expected a nonblank string", entry, i+1)
			case alias == preferred:
				return nil, fmt.Errorf("entry %d, alias %d: alias matches its preferred form", entry, i+1)
			case owner == entry:
				return nil, fmt.Errorf("entry %d, alias %d: duplicate alias", entry, i+1)
			case owner != 0:
				return nil, fmt.Errorf("entry %d, alias %d: alias conflicts with entry %d", entry, i+1, owner)
			}
			if budget != nil {
				if err := budget.addAlias(alias); err != nil {
					return nil, fmt.Errorf("entry %d, alias %d: %w", entry, i+1, err)
				}
			}
			owners[alias] = entry
		}
		dict[preferred] = aliases
	}

	if rest := bytes.TrimLeft(data[dec.InputOffset():], whitespace); len(rest) != 0 {
		return nil, fmt.Errorf("byte %d: trailing data", len(data)-len(rest)+1)
	}
	return dict, nil
}
