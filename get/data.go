package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	MoviesPath = `C:\Users\john\Desktop\scrap_movie\scraped_data\movies.json`
	SeriesPath = `C:\Users\john\Desktop\scrap_movie\scraped_data\series.json`
)

// ============================================================
// TIPOS (info se preserva con json.RawMessage)
// ============================================================

type Movie struct {
	Info        json.RawMessage `json:"info"`
	EmbedURL    string          `json:"embed_url"`
	M3U8        []string        `json:"m3u8"`
	LastScraped int64           `json:"last_scraped,omitempty"`
}

type Series struct {
	Info    json.RawMessage `json:"info"`
	Seasons []Season        `json:"seasons"`
}

type Season struct {
	SeasonNumber string    `json:"season_number"`
	Episodes     []Episode `json:"episodes"`
}

type Episode struct {
	Number      string   `json:"number"`
	Title       string   `json:"title"`
	URL         string   `json:"url"`
	EmbedURL    string   `json:"embed_url"`
	M3U8        []string `json:"m3u8"`
	LastScraped int64    `json:"last_scraped,omitempty"`
}

// Item: proyección para la UI y el worker.
type Item struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Subtitle    string   `json:"subtitle"`
	EmbedURL    string   `json:"embed_url"`
	M3U8        []string `json:"m3u8"`
	LastScraped int64    `json:"last_scraped,omitempty"`
	ExpiresAt   int64    `json:"expires_at,omitempty"`   // Unix, 0 si no se pudo parsear
	NextRefresh int64    `json:"next_refresh,omitempty"` // Unix estimado del próximo refresco
	SeriesTitle string   `json:"series_title,omitempty"`
}

// ============================================================
// LOAD
// ============================================================

func loadMovies() ([]Movie, error) {
	raw, err := os.ReadFile(MoviesPath)
	if err != nil {
		return nil, fmt.Errorf("leer movies.json: %w", err)
	}
	var movies []Movie
	if err := json.Unmarshal(raw, &movies); err != nil {
		return nil, fmt.Errorf("parsear movies.json: %w", err)
	}
	for i := range movies {
		if movies[i].M3U8 == nil {
			movies[i].M3U8 = []string{}
		}
	}
	return movies, nil
}

func loadSeries() ([]Series, error) {
	raw, err := os.ReadFile(SeriesPath)
	if err != nil {
		return nil, fmt.Errorf("leer series.json: %w", err)
	}
	var series []Series
	if err := json.Unmarshal(raw, &series); err != nil {
		return nil, fmt.Errorf("parsear series.json: %w", err)
	}
	for si := range series {
		for se := range series[si].Seasons {
			for ei := range series[si].Seasons[se].Episodes {
				ep := &series[si].Seasons[se].Episodes[ei]
				if ep.M3U8 == nil {
					ep.M3U8 = []string{}
				}
			}
		}
	}
	return series, nil
}

// ============================================================
// SAVE (backup + escritura atómica)
// ============================================================

func saveMovies(movies []Movie) error  { return saveJSONAtomic(MoviesPath, movies) }
func saveSeries(series []Series) error { return saveJSONAtomic(SeriesPath, series) }

func saveJSONAtomic(path string, v interface{}) error {
	if _, statErr := os.Stat(path); statErr == nil {
		if src, readErr := os.ReadFile(path); readErr == nil {
			if writeErr := os.WriteFile(path+".bak", src, 0644); writeErr != nil {
				log.Printf("⚠️  backup falló: %v", writeErr)
			}
		}
	}
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal JSON: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0644); err != nil {
		return fmt.Errorf("escribir %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("renombrar a %s: %w", path, err)
	}
	return nil
}

// ============================================================
// IDs
// ============================================================

func movieID(i int) string { return fmt.Sprintf("movie:%d", i) }
func episodeID(si, se int, epNumber string) string {
	return fmt.Sprintf("ep:%d:%d:%s", si, se, epNumber)
}

// ============================================================
// ITEMS (lectura fresca + cálculo de expiración)
// ============================================================

func AllItems() ([]Item, error) {
	movies, err := loadMovies()
	if err != nil {
		return nil, err
	}
	series, err := loadSeries()
	if err != nil {
		return nil, err
	}

	var items []Item

	for i, m := range movies {
		it := Item{
			ID:          movieID(i),
			Type:        "movie",
			Title:       extractTitle(m.Info),
			EmbedURL:    m.EmbedURL,
			M3U8:        m.M3U8,
			LastScraped: m.LastScraped,
		}
		computeExpiry(&it)
		items = append(items, it)
	}

	for si, s := range series {
		seriesTitle := extractTitle(s.Info)
		for se, season := range s.Seasons {
			for _, ep := range season.Episodes {
				it := Item{
					ID:          episodeID(si, se, ep.Number),
					Type:        "episode",
					Title:       seriesTitle,
					Subtitle:    fmt.Sprintf("T%s %s — %s", season.SeasonNumber, ep.Number, ep.Title),
					EmbedURL:    ep.EmbedURL,
					M3U8:        ep.M3U8,
					LastScraped: ep.LastScraped,
					SeriesTitle: seriesTitle,
				}
				computeExpiry(&it)
				items = append(items, it)
			}
		}
	}

	return items, nil
}

func extractTitle(info json.RawMessage) string {
	if len(info) == 0 {
		return "(sin título)"
	}
	var tmp struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(info, &tmp); err != nil || tmp.Title == "" {
		return "(sin título)"
	}
	return tmp.Title
}

// computeExpiry rellena ExpiresAt y NextRefresh en el Item.
func computeExpiry(it *Item) {
	// 1. Buscar la expiración más temprana entre todas las URLs.
	var earliest time.Time
	for _, u := range it.M3U8 {
		if exp, ok := parseExpiry(u); ok {
			if earliest.IsZero() || exp.Before(earliest) {
				earliest = exp
			}
		}
	}

	if !earliest.IsZero() {
		it.ExpiresAt = earliest.Unix()
		// Próximo refresco = expiración - 10 min
		it.NextRefresh = earliest.Add(-RefreshBeforeExpiry).Unix()
		return
	}

	// 2. Fallback: last_scraped + FallbackTTL - RefreshBeforeExpiry
	if it.LastScraped > 0 {
		refreshAt := time.Unix(it.LastScraped, 0).
			Add(FallbackTTL).Add(-RefreshBeforeExpiry)
		it.NextRefresh = refreshAt.Unix()
	}
}

// parseExpiry intenta sacar el timestamp Unix de expiración de una URL m3u8.
func parseExpiry(rawURL string) (time.Time, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return time.Time{}, false
	}
	q := u.Query()

	// 1. Parámetros típicos
	for _, key := range []string{"expires", "exp", "Expires", "valid_until", "until", "e"} {
		if v := q.Get(key); v != "" {
			if ts, err := strconv.ParseInt(v, 10, 64); err == nil {
				if ts > 1e12 {
					ts /= 1000
				}
				return time.Unix(ts, 0), true
			}
		}
	}

	// 2. Fallback: cualquier valor de 10/13 dígitos que parezca timestamp
	for _, vals := range q {
		for _, v := range vals {
			if len(v) == 10 || len(v) == 13 {
				if ts, err := strconv.ParseInt(v, 10, 64); err == nil {
					if len(v) == 13 {
						ts /= 1000
					}
					t := time.Unix(ts, 0)
					if t.Year() >= 2024 && t.Year() <= 2100 {
						return t, true
					}
				}
			}
		}
	}

	return time.Time{}, false
}

// ============================================================
// UPDATE
// ============================================================

// UpdateM3U8 reemplaza las URLs y actualiza last_scraped.
func UpdateM3U8(id string, urls []string, now int64) error {
	switch {
	case strings.HasPrefix(id, "movie:"):
		idx, err := strconv.Atoi(strings.TrimPrefix(id, "movie:"))
		if err != nil {
			return fmt.Errorf("ID inválido: %s", id)
		}
		movies, err := loadMovies()
		if err != nil {
			return err
		}
		if idx < 0 || idx >= len(movies) {
			return fmt.Errorf("índice fuera de rango: %d", idx)
		}
		movies[idx].M3U8 = urls
		movies[idx].LastScraped = now
		return saveMovies(movies)

	case strings.HasPrefix(id, "ep:"):
		parts := strings.Split(id, ":")
		if len(parts) != 4 {
			return fmt.Errorf("ID inválido: %s", id)
		}
		si, e1 := strconv.Atoi(parts[1])
		se, e2 := strconv.Atoi(parts[2])
		epNum := parts[3]
		if e1 != nil || e2 != nil {
			return fmt.Errorf("ID inválido: %s", id)
		}
		series, err := loadSeries()
		if err != nil {
			return err
		}
		if si < 0 || si >= len(series) || se < 0 || se >= len(series[si].Seasons) {
			return fmt.Errorf("índices fuera de rango: %s", id)
		}
		found := false
		for ei := range series[si].Seasons[se].Episodes {
			ep := &series[si].Seasons[se].Episodes[ei]
			if ep.Number == epNum {
				ep.M3U8 = urls
				ep.LastScraped = now
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("episodio no encontrado: %s", epNum)
		}
		return saveSeries(series)

	default:
		return fmt.Errorf("tipo de ID desconocido: %s", id)
	}
}

// FindItem busca un Item por ID con lectura fresca.
func FindItem(id string) (*Item, error) {
	items, err := AllItems()
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].ID == id {
			return &items[i], nil
		}
	}
	return nil, fmt.Errorf("ID no encontrado: %s", id)
}
