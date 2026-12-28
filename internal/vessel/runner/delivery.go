package runner

import (
	"os"

	"underswell/internal/vessel/wire"
)

// delivery is the sealed bytes with the bytes of every present artifact.
func delivery(sealed []byte, work string) (wire.Delivery, error) {
	var res wire.Result
	if err := wire.Decode(sealed, &res); err != nil {
		return wire.Delivery{}, err
	}
	d := wire.Delivery{Protocol: wire.Protocol, Result: sealed}
	for _, a := range res.Artifacts {
		if a.Status != wire.Present {
			continue
		}
		b, err := readIn(work, a.Path)
		if err != nil {
			return d, err
		}
		d.Artifacts = append(d.Artifacts, wire.ArtifactBytes{Path: a.Path, Bytes: b})
	}
	return d, nil
}

// readIn reads a file below dir through os.Root: never through a symlink out of it.
func readIn(dir, name string) ([]byte, error) {
	ws, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer ws.Close()
	return ws.ReadFile(name)
}
