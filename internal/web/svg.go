package web

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

var hexRe = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)

func validHex(s string) bool { return hexRe.MatchString(s) }

var patterns = map[string]string{
	"woven":    `<path d="M0 7h168M0 14h168M0 21h168M0 28h168M0 35h168M0 42h168M0 49h168M7 0v56M14 0v56M21 0v56M28 0v56M35 0v56M42 0v56M49 0v56M56 0v56M63 0v56M70 0v56M77 0v56M84 0v56M91 0v56M98 0v56M105 0v56M112 0v56M119 0v56M126 0v56M133 0v56M140 0v56M147 0v56M154 0v56M161 0v56" stroke="#000" stroke-opacity=".12" fill="none"/>`,
	"pile":     `<pattern id="p" width="6" height="6" patternUnits="userSpaceOnUse"><circle cx="3" cy="3" r="1.2" fill="#fff" fill-opacity=".35"/></pattern><rect width="168" height="56" fill="url(#p)"/>`,
	"textured": `<path d="M0 10q10-8 21 0t21 0 21 0 21 0 21 0 21 0 21 0 21 0M0 28q10-8 21 0t21 0 21 0 21 0 21 0 21 0 21 0 21 0M0 46q10-8 21 0t21 0 21 0 21 0 21 0 21 0 21 0 21 0" stroke="#000" stroke-opacity=".18" fill="none"/>`,
	"coated":   `<path d="M-20 56L40 0M10 56L70 0M40 56L100 0M70 56L130 0M100 56L160 0M130 56L190 0" stroke="#fff" stroke-opacity=".35" stroke-width="6" fill="none"/>`,
	"sheer":    `<path d="M0 4h168M0 8h168M0 12h168M0 16h168M0 20h168M0 24h168M0 28h168M0 32h168M0 36h168M0 40h168M0 44h168M0 48h168M0 52h168" stroke="#fff" stroke-opacity=".5" fill="none"/>`,
}

func (s *Server) swatchSVG(w http.ResponseWriter, r *http.Request) {
	hex := r.URL.Query().Get("hex")
	if !validHex(hex) {
		hex = fallbackHex
	}
	pat := patterns[r.URL.Query().Get("class")]
	if pat == "" {
		pat = patterns["woven"]
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 168 56" role="img" aria-label="Swatch preview"><rect width="168" height="56" fill="#%s"/>%s</svg>`, hex, pat)
}

func (s *Server) stripSVG(w http.ResponseWriter, r *http.Request) {
	var hexes []string
	for h := range strings.SplitSeq(r.URL.Query().Get("h"), ",") {
		if validHex(h) {
			hexes = append(hexes, h)
		}
		if len(hexes) == 40 {
			break
		}
	}
	if len(hexes) == 0 {
		hexes = []string{fallbackHex}
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 213" preserveAspectRatio="none" role="img" aria-label="Colours in the book">`)
	width := 160.0 / float64(len(hexes))
	for i, h := range hexes {
		fmt.Fprintf(&b, `<rect x="%.2f" y="0" width="%.2f" height="213" fill="#%s"/>`, float64(i)*width, width+0.5, h)
	}
	b.WriteString(`<path d="M0 71H160M0 142H160" stroke="#000" stroke-opacity=".15"/></svg>`)
	fmt.Fprint(w, b.String())
}
