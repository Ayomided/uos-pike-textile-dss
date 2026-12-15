package rules

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"os"
	"path"
)

var FileNames = [4]string{"constraints.json", "costing.json", "capacity.json", "calendar.json"}

type Files map[string][]byte

func LoadDir(dir string) (*Set, error) { return Load(os.DirFS(dir), ".") }

func Load(fsys fs.FS, dir string) (*Set, error) {
	files := Files{}
	for _, name := range FileNames {
		b, err := fs.ReadFile(fsys, path.Join(dir, name))
		if err != nil {
			return nil, ErrLoadFailed
		}
		files[name] = b
	}
	return Parse(files)
}

func Parse(files Files) (*Set, error) {
	s := &Set{}
	dst := map[string]any{
		"constraints.json": &s.Constraints, "costing.json": &s.Costing,
		"capacity.json": &s.Capacity, "calendar.json": &s.Calendar,
	}
	for _, name := range FileNames {
		b, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("rules: missing %s", name)
		}
		dec := jsontext.NewDecoder(bytes.NewReader(b), json.OmitZeroStructFields(true))
		if err := json.UnmarshalDecode(dec, dst[name]); err != nil {
			return nil, fmt.Errorf("rules: %s: %w", name, err)
		}
	}
	s.Reindex()
	return s, nil
}

func Marshal(s *Set) (Files, error) {
	out := Files{}
	for n, v := range map[string]any{
		"constraints.json": s.Constraints, "costing.json": s.Costing,
		"capacity.json": s.Capacity, "calendar.json": s.Calendar,
	} {
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[n] = append(b, '\n')
	}
	return out, nil
}
