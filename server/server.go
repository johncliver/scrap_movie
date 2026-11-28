package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type CastMember struct {
	Name      string `json:"name"`
	Character string `json:"character"`
	Image     string `json:"image"`
}

type MovieInfo struct {
	Title         string            `json:"title"`
	URL           string            `json:"url"`
	Background    string            `json:"background"`
	Poster        string            `json:"poster"`
	TitleImage    string            `json:"title_image"`
	Badges        []string          `json:"badges"`
	OriginalTitle string            `json:"original_title"`
	Tagline       string            `json:"tagline"`
	Ratings       []string          `json:"ratings"`
	Categories    []string          `json:"categories"`
	Description   string            `json:"description"`
	Cast          []CastMember      `json:"cast"`
	Gallery       []string          `json:"gallery"`
	ExtraInfo     map[string]string `json:"extra_info"`
	Keywords      []string          `json:"keywords"`
}

type Movie struct {
	Info        MovieInfo `json:"info"`
	EmbedURL    string    `json:"embed_url"`
	M3U8        []string  `json:"m3u8"`
	LastScraped int64     `json:"last_scraped"`
	ID          int
}

type Episode struct {
	Number      string   `json:"number"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	EmbedURL    string   `json:"embed_url"`
	M3U8        []string `json:"m3u8"`
	LastScraped int64    `json:"last_scraped"`
}

type Season struct {
	SeasonNumber string    `json:"season_number"`
	Episodes     []Episode `json:"episodes"`
}

type Series struct {
	Info    MovieInfo `json:"info"`
	Seasons []Season  `json:"seasons"`
	ID      int
}

type PageViewData struct {
	Info      MovieInfo
	StreamURL string
	EmbedURL  string
	M3U8List  []string
	Seasons   []Season
	ActiveEp  string
	Canonical string
}

// ============================================================
// RUTAS Y CONFIGURACIÓN
// ============================================================

const (
	MoviesJSONPath = `C:\Users\john\Desktop\scrap_movie\scraped_data\movies.json`
	SeriesJSONPath = `C:\Users\john\Desktop\scrap_movie\scraped_data\series.json`

	JSONCheckInterval = 3 * time.Second
)

var (
	dataMu      sync.RWMutex
	movies      []Movie
	series      []Series
	moviesMTime time.Time
	seriesMTime time.Time

	templates *template.Template
	baseDir   string
)

func init() {
	_, filename, _, ok := runtime.Caller(0)
	if ok {
		baseDir = filepath.Dir(filename)
	} else {
		baseDir, _ = os.Getwd()
	}
}

// ============================================================
// CARGA DE TEMPLATES Y DATOS
// ============================================================

func loadTemplates() {
	pattern := filepath.Join(baseDir, "templates", "*.html")

	funcMap := template.FuncMap{
		"lower": strings.ToLower,
		"join":  strings.Join,
		"mod":   func(a, b int) int { return a % b },
	}

	var err error
	templates, err = template.New("").Funcs(funcMap).ParseGlob(pattern)
	if err != nil {
		log.Fatalf("Error cargando templates HTML en %s: %v", pattern, err)
	}
}

func loadJSON[T any](relPath, fallbackPath string, target *T) error {
	fullRel := filepath.Join(baseDir, relPath)
	file, err := os.Open(fullRel)
	if err != nil {
		file, err = os.Open(fallbackPath)
		if err != nil {
			return err
		}
	}
	defer file.Close()
	return json.NewDecoder(file).Decode(target)
}

func fileMTime(path string) (time.Time, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return st.ModTime(), true
}

func reloadMovies() {
	var m []Movie
	if err := loadJSON(filepath.Join("..", "scraped_data", "movies.json"), MoviesJSONPath, &m); err != nil {
		log.Printf("⚠️  no se pudo cargar movies.json: %v", err)
		return
	}
	for i := range m {
		m[i].ID = i
	}
	mt, _ := fileMTime(MoviesJSONPath)

	dataMu.Lock()
	movies = m
	moviesMTime = mt
	dataMu.Unlock()

	log.Printf("✅ movies.json recargado: %d películas", len(m))
}

func reloadSeries() {
	var s []Series
	if err := loadJSON(filepath.Join("..", "scraped_data", "series.json"), SeriesJSONPath, &s); err != nil {
		log.Printf("⚠️  no se pudo cargar series.json: %v", err)
		return
	}
	for i := range s {
		s[i].ID = i
	}
	mt, _ := fileMTime(SeriesJSONPath)

	dataMu.Lock()
	series = s
	seriesMTime = mt
	dataMu.Unlock()

	log.Printf("✅ series.json recargado: %d series", len(s))
}

func loadData() {
	var m []Movie
	if err := loadJSON(filepath.Join("..", "scraped_data", "movies.json"), MoviesJSONPath, &m); err != nil {
		log.Printf("⚠️  movies.json inicial: %v", err)
	} else {
		for i := range m {
			m[i].ID = i
		}
	}
	mtM, _ := fileMTime(MoviesJSONPath)

	var s []Series
	if err := loadJSON(filepath.Join("..", "scraped_data", "series.json"), SeriesJSONPath, &s); err != nil {
		log.Printf("⚠️  series.json inicial: %v", err)
	} else {
		for i := range s {
			s[i].ID = i
		}
	}
	mtS, _ := fileMTime(SeriesJSONPath)

	dataMu.Lock()
	movies = m
	series = s
	moviesMTime = mtM
	seriesMTime = mtS
	dataMu.Unlock()

	log.Printf("📚 Datos iniciales: %d películas, %d series", len(m), len(s))
}

func watchJSON(interval time.Duration) {
	log.Printf("👀 Vigilando JSON cada %v", interval)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for range ticker.C {
		dataMu.RLock()
		prevM := moviesMTime
		prevS := seriesMTime
		dataMu.RUnlock()

		if mt, ok := fileMTime(MoviesJSONPath); ok && !mt.Equal(prevM) {
			log.Println("📥 Cambio detectado en movies.json")
			reloadMovies()
		}
		if mt, ok := fileMTime(SeriesJSONPath); ok && !mt.Equal(prevS) {
			log.Println("📥 Cambio detectado en series.json")
			reloadSeries()
		}
	}
}

// ============================================================
// HELPERS HTTP
// ============================================================

// getScheme detecta si la petición vino por HTTPS (directo o por proxy).
// Esto es CRÍTICO para WhatsApp: los previews solo funcionan con URLs HTTPS.
func getScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if proto := r.Header.Get("X-Forwarded-Scheme"); proto != "" {
		return proto
	}
	return "http"
}

// absoluteURL construye la URL absoluta con el esquema correcto (http/https).
func absoluteURL(r *http.Request) string {
	return getScheme(r) + "://" + r.Host + r.URL.RequestURI()
}

// ============================================================
// MAIN
// ============================================================

func main() {
	loadTemplates()
	loadData()

	go watchJSON(JSONCheckInterval)

	mux := http.NewServeMux()
	mux.HandleFunc("/", handleHome)
	mux.HandleFunc("/movie/", handleMovieDetail)
	mux.HandleFunc("/series/", handleSeriesDetail)
	mux.HandleFunc("/proxy", handleStreamProxy)

	port := ":8080"
	fmt.Printf("Servidor iniciado en http://localhost%s\n", port)
	if err := http.ListenAndServe(port, mux); err != nil {
		log.Fatalf("Error iniciando el servidor: %v", err)
	}
}

// ============================================================
// PROXY
// ============================================================

func getBestStreamList(rawList []string) []string {
	if len(rawList) == 0 {
		return nil
	}

	ordered := make([]string, len(rawList))
	copy(ordered, rawList)

	sort.SliceStable(ordered, func(i, j int) bool {
		iIsMaster := strings.Contains(ordered[i], "master.m3u8")
		jIsMaster := strings.Contains(ordered[j], "master.m3u8")
		if iIsMaster != jIsMaster {
			return !iIsMaster
		}
		return i < j
	})

	client := &http.Client{Timeout: 2500 * time.Millisecond}
	var working []string
	var fallback []string

	for _, rawURL := range ordered {
		req, err := http.NewRequest("GET", rawURL, nil)
		if err != nil {
			fallback = append(fallback, rawURL)
			continue
		}
		req.Header.Set("Referer", "https://sololatino.net/")
		req.Header.Set("Origin", "https://sololatino.net")
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

		resp, err := client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			buf := make([]byte, 64)
			n, _ := resp.Body.Read(buf)
			resp.Body.Close()

			if strings.Contains(string(buf[:n]), "#EXTM3U") {
				working = append(working, rawURL)
				continue
			}
		} else if resp != nil {
			resp.Body.Close()
		}
		fallback = append(fallback, rawURL)
	}

	finalRaw := append(working, fallback...)
	var proxied []string
	for _, u := range finalRaw {
		proxied = append(proxied, "/proxy?url="+url.QueryEscape(u))
	}
	return proxied
}

func handleStreamProxy(w http.ResponseWriter, r *http.Request) {
	rawURL := r.URL.Query().Get("url")
	if rawURL == "" {
		http.Error(w, "URL requerida", http.StatusBadRequest)
		return
	}

	targetURL, err := url.Parse(rawURL)
	if err != nil {
		http.Error(w, "URL inválida", http.StatusBadRequest)
		return
	}

	req, err := http.NewRequest("GET", targetURL.String(), nil)
	if err != nil {
		http.Error(w, "Error creando petición", http.StatusInternalServerError)
		return
	}

	req.Header.Set("Referer", "https://sololatino.net/")
	req.Header.Set("Origin", "https://sololatino.net")
	req.Header.Set("User-Agent", r.UserAgent())

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		http.Error(w, "Error conectando al servidor de video", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for k, vv := range resp.Header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(resp.StatusCode)

	if strings.Contains(resp.Header.Get("Content-Type"), "mpegurl") || strings.HasSuffix(targetURL.Path, ".m3u8") {
		bodyBytes, _ := io.ReadAll(resp.Body)
		content := string(bodyBytes)

		lines := strings.Split(content, "\n")
		var rewrittenLines []string
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
				relURL, err := url.Parse(trimmed)
				if err == nil {
					resolved := targetURL.ResolveReference(relURL).String()
					rewrittenLines = append(rewrittenLines, "/proxy?url="+url.QueryEscape(resolved))
				} else {
					rewrittenLines = append(rewrittenLines, line)
				}
			} else if strings.Contains(trimmed, `URI="`) {
				start := strings.Index(trimmed, `URI="`) + 5
				end := strings.Index(trimmed[start:], `"`)
				if end > 0 {
					uriVal := trimmed[start : start+end]
					if relURL, err := url.Parse(uriVal); err == nil {
						resolved := "/proxy?url=" + url.QueryEscape(targetURL.ResolveReference(relURL).String())
						line = strings.Replace(line, uriVal, resolved, 1)
					}
				}
				rewrittenLines = append(rewrittenLines, line)
			} else {
				rewrittenLines = append(rewrittenLines, line)
			}
		}
		w.Write([]byte(strings.Join(rewrittenLines, "\n")))
	} else {
		io.Copy(w, resp.Body)
	}
}

// ============================================================
// HANDLERS
// ============================================================

func handleHome(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	dataMu.RLock()
	m := movies
	s := series
	dataMu.RUnlock()

	type FeaturedItem struct {
		Type string
		ID   int
		Info MovieInfo
	}

	sortedMovies := make([]Movie, len(m))
	copy(sortedMovies, m)
	sort.SliceStable(sortedMovies, func(i, j int) bool {
		return sortedMovies[i].LastScraped > sortedMovies[j].LastScraped
	})

	type seriesWithTime struct {
		S    Series
		Time int64
	}
	seriesTimes := make([]seriesWithTime, len(s))
	for i, sr := range s {
		var latest int64
		for _, season := range sr.Seasons {
			for _, ep := range season.Episodes {
				if ep.LastScraped > latest {
					latest = ep.LastScraped
				}
			}
		}
		seriesTimes[i] = seriesWithTime{S: sr, Time: latest}
	}
	sort.SliceStable(seriesTimes, func(i, j int) bool {
		return seriesTimes[i].Time > seriesTimes[j].Time
	})

	const maxFeatured = 5
	featured := []FeaturedItem{}
	mi, si := 0, 0
	for len(featured) < maxFeatured && (mi < len(sortedMovies) || si < len(seriesTimes)) {
		if mi < len(sortedMovies) {
			featured = append(featured, FeaturedItem{
				Type: "movie",
				ID:   sortedMovies[mi].ID,
				Info: sortedMovies[mi].Info,
			})
			mi++
		}
		if len(featured) < maxFeatured && si < len(seriesTimes) {
			featured = append(featured, FeaturedItem{
				Type: "series",
				ID:   seriesTimes[si].S.ID,
				Info: seriesTimes[si].S.Info,
			})
			si++
		}
	}

	data := map[string]interface{}{
		"Movies":    m,
		"Series":    s,
		"Featured":  featured,
		"Canonical": absoluteURL(r),
	}
	templates.ExecuteTemplate(w, "home.html", data)
}

func handleMovieDetail(w http.ResponseWriter, r *http.Request) {
	var id int
	if _, err := fmt.Sscanf(r.URL.Path, "/movie/%d", &id); err != nil {
		http.NotFound(w, r)
		return
	}

	dataMu.RLock()
	if id < 0 || id >= len(movies) {
		dataMu.RUnlock()
		http.NotFound(w, r)
		return
	}
	m := movies[id]
	dataMu.RUnlock()

	proxiedList := getBestStreamList(m.M3U8)
	streamURL := ""
	if len(proxiedList) > 0 {
		streamURL = proxiedList[0]
	}

	data := PageViewData{
		Info:      m.Info,
		StreamURL: streamURL,
		EmbedURL:  m.EmbedURL,
		M3U8List:  proxiedList,
		Canonical: absoluteURL(r),
	}
	templates.ExecuteTemplate(w, "detail.html", data)
}

func handleSeriesDetail(w http.ResponseWriter, r *http.Request) {
	var id int
	if _, err := fmt.Sscanf(r.URL.Path, "/series/%d", &id); err != nil {
		http.NotFound(w, r)
		return
	}

	dataMu.RLock()
	if id < 0 || id >= len(series) {
		dataMu.RUnlock()
		http.NotFound(w, r)
		return
	}
	s := series[id]
	dataMu.RUnlock()

	epQuery := r.URL.Query().Get("ep")

	var selectedEp Episode
	hasEp := false
	if len(s.Seasons) > 0 && len(s.Seasons[0].Episodes) > 0 {
		selectedEp = s.Seasons[0].Episodes[0]
		hasEp = true
		if epQuery != "" {
			for _, season := range s.Seasons {
				for _, ep := range season.Episodes {
					if ep.Number == epQuery {
						selectedEp = ep
						break
					}
				}
			}
		}
	}

	var proxiedList []string
	streamURL := ""
	if hasEp {
		proxiedList = getBestStreamList(selectedEp.M3U8)
		if len(proxiedList) > 0 {
			streamURL = proxiedList[0]
		}
	}

	data := PageViewData{
		Info:      s.Info,
		StreamURL: streamURL,
		EmbedURL:  selectedEp.EmbedURL,
		M3U8List:  proxiedList,
		Seasons:   s.Seasons,
		ActiveEp:  selectedEp.Number,
		Canonical: absoluteURL(r),
	}
	templates.ExecuteTemplate(w, "detail.html", data)
}
