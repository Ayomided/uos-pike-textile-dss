package catalogue

import (
	"encoding/json/v2"
	"sort"
	"strings"

	"adediiji.uk/uos-pike-textile-dss/data"
)

type Colour struct {
	ID   string `json:"-"`
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

type ColourCatalogue struct {
	byID   map[string]Colour
	byName map[string]string
	ids    []string
}

func LoadColours() (*ColourCatalogue, error) { return Parse(data.PantoneJSON) }

func Parse(b []byte) (*ColourCatalogue, error) {
	raw := map[string]Colour{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	c := &ColourCatalogue{byID: make(map[string]Colour, len(raw)), byName: make(map[string]string, len(raw))}
	for id, col := range raw {
		col.ID = id
		c.byID[id] = col
		c.ids = append(c.ids, id)
	}
	sort.Strings(c.ids)
	for _, id := range c.ids {
		if k := normalise(c.byID[id].Name); k != "" {
			if _, taken := c.byName[k]; !taken {
				c.byName[k] = id
			}
		}
	}
	return c, nil
}

func (c *ColourCatalogue) Has(id string) bool { _, ok := c.byID[id]; return ok }

func (c *ColourCatalogue) Get(id string) (Colour, bool) { col, ok := c.byID[id]; return col, ok }

func (c *ColourCatalogue) Len() int { return len(c.ids) }

// All returns every colour ordered by id.
func (c *ColourCatalogue) All() []Colour {
	out := make([]Colour, 0, len(c.ids))
	for _, id := range c.ids {
		out = append(out, c.byID[id])
	}
	return out
}

func normalise(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), " ", "-")
}

// Resolve turns what a designer typed, an id or a colour name, into an id.
func (c *ColourCatalogue) Resolve(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if c.Has(s) {
		return s, true
	}
	id, ok := c.byName[normalise(s)]
	return id, ok
}

// Search returns up to limit colours whose id or name contains q.
func (c *ColourCatalogue) Search(q string, limit int) []Colour {
	q = normalise(q)
	var out []Colour
	for _, id := range c.ids {
		col := c.byID[id]
		if q == "" || strings.Contains(id, q) || strings.Contains(normalise(col.Name), q) {
			out = append(out, col)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}
