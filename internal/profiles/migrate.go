package profiles

import "fmt"

// migrations[n] upgrades a profile file from schema n to n+1. Each step is a
// pure function over the raw JSON and must have a test with a real vN file.
// Schema 1 is the first one, so there are none yet.
var migrations = map[int]func([]byte) ([]byte, error){}

func migrate(data []byte, from int) ([]byte, error) {
	for v := from; v < SchemaVersion; v++ {
		step, ok := migrations[v]
		if !ok {
			return nil, fmt.Errorf("no migration from profile schema %d to %d", v, v+1)
		}
		var err error
		if data, err = step(data); err != nil {
			return nil, fmt.Errorf("migrate profile schema %d to %d: %w", v, v+1, err)
		}
	}
	return data, nil
}
