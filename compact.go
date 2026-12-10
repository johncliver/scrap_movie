package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"regexp"
	"strings"
)

const (
	siteBase = "https://sololatino.net"
	tmdbBase = "https://image.tmdb.org/t/p/original"
	siteDir  = "server/site"
)

var tmdbRe = regexp.MustCompile(`^https?://image\.tmdb\.org/t/p/[a-z0-9]+(/[^/?#]+)$`)

type cCast struct {
	N string `json:"n"`
	C string `json:"c,omitempty"`
	I string `json:"i,omitempty"`
}

type cInfo struct {
	S string            `json:"s"`
	T string            `json:"t"`
	O string            `json:"o,omitempty"`
	H string            `json:"h,omitempty"`
	B string            `json:"b,omitempty"`
	P string            `json:"p,omitempty"`
	L string            `json:"l,omitempty"`
	A []string          `json:"a,omitempty"`
	R []string          `json:"r,omitempty"`
	C []string          `json:"c,omitempty"`
	D string            `json:"d,omitempty"`
	M []cCast           `json:"m,omitempty"`
	G []string          `json:"g,omitempty"`
	X map[string]string `json:"x,omitempty"`
	K []string          `json:"k,omitempty"`
}

type cMovie struct {
	cInfo
	E string `json:"e,omitempty"`
}

type cEp struct {
	N string `json:"n"`
	T string `json:"t,omitempty"`
	U string `json:"u,omitempty"`
	E string `json:"e,omitempty"`
}

type cSeason struct {
	N string `json:"n"`
	E []cEp  `json:"e"`
}

type cSeries struct {
	cInfo
	Z []cSeason `json:"z,omitempty"`
}

func absURL(h string) string {
	if strings.HasPrefix(h, "/") {
		return siteBase + h
	}
	return h
}

func packImg(u string) string {
	if m := tmdbRe.FindStringSubmatch(u); m != nil {
		return m[1]
	}
	return u
}

func unpackImg(u string) string {
	if strings.HasPrefix(u, "/") {
		return tmdbBase + u
	}
	return u
}

func packURL(u, kind string) string {
	pre := siteBase + "/" + kind + "/"
	if strings.HasPrefix(u, pre) {
		return strings.Trim(strings.TrimPrefix(u, pre), "/")
	}
	return u
}

func unpackURL(s, kind string) string {
	if s == "" || strings.Contains(s, "://") {
		return s
	}
	return siteBase + "/" + kind + "/" + s
}

func packEmbed(u string) string { return strings.TrimPrefix(u, "https://") }

func unpackEmbed(u string) string {
	if u == "" || strings.HasPrefix(u, "http") {
		return u
	}
	return "https://" + u
}

func packInfo(i MovieInfo, kind string) cInfo {
	c := cInfo{S: packURL(i.URL, kind), T: i.Title, O: i.OriginalTitle, H: i.Tagline,
		B: packImg(i.Background), P: packImg(i.Poster), L: packImg(i.TitleImage),
		A: i.Badges, R: i.Ratings, C: i.Categories, D: i.Description, X: i.ExtraInfo, K: i.Keywords}
	for _, m := range i.Cast {
		c.M = append(c.M, cCast{m.Name, m.Character, packImg(m.Image)})
	}
	for _, g := range i.Gallery {
		c.G = append(c.G, packImg(g))
	}
	return c
}

func unpackInfo(c cInfo, kind string) MovieInfo {
	i := MovieInfo{URL: unpackURL(c.S, kind), Title: c.T, OriginalTitle: c.O, Tagline: c.H,
		Background: unpackImg(c.B), Poster: unpackImg(c.P), TitleImage: unpackImg(c.L),
		Badges: c.A, Ratings: c.R, Categories: c.C, Description: c.D, ExtraInfo: c.X, Keywords: c.K}
	for _, m := range c.M {
		i.Cast = append(i.Cast, MovieCastMember{m.N, m.C, unpackImg(m.I)})
	}
	for _, g := range c.G {
		i.Gallery = append(i.Gallery, unpackImg(g))
	}
	return i
}

func derivedEpPath(slug, season, num string) string {
	return "/serie/" + slug + "/temporada-" + season + "/episodio-" + num
}

func packSeries(s SeriesData) cSeries {
	c := cSeries{cInfo: packInfo(MovieInfo(s.Info), "serie")}
	for _, se := range s.Seasons {
		cs := cSeason{N: se.SeasonNumber, E: []cEp{}}
		for _, e := range se.Episodes {
			ce := cEp{N: e.Number, T: e.Title, E: packEmbed(e.EmbedURL)}
			p := strings.TrimPrefix(cleanCanonicalURL(e.URL), siteBase)
			if p != derivedEpPath(c.S, se.SeasonNumber, e.Number) {
				ce.U = p
			}
			cs.E = append(cs.E, ce)
		}
		c.Z = append(c.Z, cs)
	}
	return c
}

func unpackSeries(c cSeries) SeriesData {
	s := SeriesData{Info: SeriesInfo(unpackInfo(c.cInfo, "serie"))}
	for _, z := range c.Z {
		se := Season{SeasonNumber: z.N}
		for _, e := range z.E {
			p := e.U
			if p == "" {
				p = derivedEpPath(c.S, z.N, e.N)
			}
			se.Episodes = append(se.Episodes, Episode{Number: e.N, Title: e.T, URL: absURL(p), EmbedURL: unpackEmbed(e.E)})
		}
		s.Seasons = append(s.Seasons, se)
	}
	return s
}

// ── Carga / guardado (acepta formato antiguo y lo convierte) ──
func backupOnce(path string, data []byte) {
	if _, err := os.Stat(path + ".bak"); err != nil {
		_ = os.WriteFile(path+".bak", data, 0644)
		log.Printf("🗂️  Copia de seguridad: %s.bak", path)
	}
}

func readJSONFile(path string, legacy, compact interface{}) (isLegacy, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	if bytes.Contains(data, []byte(`"info":`)) {
		backupOnce(path, data)
		return true, json.Unmarshal(data, legacy) == nil
	}
	if err := json.Unmarshal(data, compact); err != nil {
		backupOnce(path, data)
		log.Printf("⚠️  No se pudo leer %s: %v", path, err)
		return false, false
	}
	return false, true
}

func loadMovies() []MovieData {
	var old []MovieData
	var c []cMovie
	legacy, ok := readJSONFile(moviesFile, &old, &c)
	if !ok {
		return []MovieData{}
	}
	if legacy {
		return old
	}
	out := make([]MovieData, 0, len(c))
	for _, m := range c {
		out = append(out, MovieData{Info: unpackInfo(m.cInfo, "pelicula"), EmbedURL: unpackEmbed(m.E)})
	}
	return out
}

func saveMovies(list []MovieData) {
	out := make([]cMovie, 0, len(list))
	for _, m := range list {
		out = append(out, cMovie{packInfo(m.Info, "pelicula"), packEmbed(m.EmbedURL)})
	}
	saveJSON(moviesFile, out)
}

// ── NUEVO: load/save parametrizados por archivo ──
func loadSeriesFrom(path string) []SeriesData {
	var old []SeriesData
	var c []cSeries
	legacy, ok := readJSONFile(path, &old, &c)
	if !ok {
		return []SeriesData{}
	}
	if legacy {
		return old
	}
	out := make([]SeriesData, 0, len(c))
	for _, s := range c {
		out = append(out, unpackSeries(s))
	}
	return out
}

func saveSeriesTo(path string, list []SeriesData) {
	out := make([]cSeries, 0, len(list))
	for _, s := range list {
		out = append(out, packSeries(s))
	}
	saveJSON(path, out)
}

// Wrappers de compatibilidad (default = series.json)
func loadSeries() []SeriesData     { return loadSeriesFrom(seriesFile) }
func saveSeries(list []SeriesData) { saveSeriesTo(seriesFile, list) }

// migrateExisting reescribe TODOS los JSON existentes en formato compacto.
func migrateExisting() {
	storageMu.Lock()
	defer storageMu.Unlock()
	ensureDataDir()
	if _, err := os.Stat(moviesFile); err == nil {
		saveMovies(loadMovies())
	}
	for _, f := range []string{seriesFile, animesFile, doramasFile} {
		if _, err := os.Stat(f); err == nil {
			saveSeriesTo(f, loadSeriesFrom(f))
		}
	}
	publishToSite()
}

// publishToSite copia los 4 JSON a site/.
// publishToSite: ya NO copia archivos (dataDir == siteDir). Solo incrusta
// los JSON en site/index.html.
func publishToSite() {
	_ = os.MkdirAll(siteDir, 0755)
	inlineIntoHTML()
	log.Printf("📦 JSON incrustados en %s/index.html", siteDir)
}

// inlineIntoHTML mete los 4 JSON en site/index.html.
func inlineIntoHTML() {
	page := siteDir + "/index.html"
	b, err := os.ReadFile(page)
	if err != nil {
		return
	}
	html := string(b)
	files := map[string]string{
		"dm":   moviesFile,
		"ds":   seriesFile,
		"dan":  animesFile,
		"ddor": doramasFile,
	}
	for id, f := range files {
		d, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		// Escapar "</" → "<\/" para no cerrar el script inline
		data := strings.ReplaceAll(string(d), "</", "<\\/")
		open := `<script id="` + id + `" type="application/json">`
		i := strings.Index(html, open)
		if i < 0 {
			continue // el HTML no tiene ese slot → se omite silenciosamente
		}
		j := strings.Index(html[i:], "</script>")
		if j < 0 {
			continue
		}
		html = html[:i+len(open)] + data + html[i+j:]
	}
	_ = os.WriteFile(page, []byte(html), 0644)
}