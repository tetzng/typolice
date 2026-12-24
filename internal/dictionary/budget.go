package dictionary

import (
	"fmt"
	"io"
)

const (
	maxFileBytes  = 256 << 10
	maxAliases    = 2048
	maxAliasBytes = 24 << 10
	maxAliasLen   = 128
)

// Budget tracks all custom dictionaries in one CLI invocation.
// The zero value starts with the full allowance.
type Budget struct {
	fileBytes  int
	aliases    int
	aliasBytes int
}

// Read charges each alias, including those overridden by a later file.
func (b *Budget) Read(r io.Reader) (map[string][]string, error) {
	remaining := maxFileBytes - b.fileBytes
	data, err := io.ReadAll(io.LimitReader(r, int64(remaining)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > remaining {
		return nil, fmt.Errorf("byte %d: combined dictionary size exceeds %d bytes", remaining+1, maxFileBytes)
	}

	next := *b
	next.fileBytes += len(data)
	dict, err := decode(data, &next)
	if err != nil {
		return nil, err
	}
	*b = next
	return dict, nil
}

func (b *Budget) addAlias(alias string) error {
	switch {
	case len(alias) > maxAliasLen:
		return fmt.Errorf("alias exceeds %d bytes", maxAliasLen)
	case b.aliases == maxAliases:
		return fmt.Errorf("combined alias count exceeds %d", maxAliases)
	case b.aliasBytes+len(alias) > maxAliasBytes:
		return fmt.Errorf("combined alias size exceeds %d bytes", maxAliasBytes)
	}
	b.aliases++
	b.aliasBytes += len(alias)
	return nil
}
