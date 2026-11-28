package main

import (
	"encoding/json"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"
)

const (
	dataDir    = "scraped_data"
	moviesFile = dataDir + "/movies.json"
	seriesFile = dataDir + "/series.json"
)

var storageMu sync.Mutex

func ensureDataDir() {
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		log.Printf("⚠️  No se pudo crear %s: %v", dataDir, err)
	}
}

func loadList[T any](path string) []T {
	list := make([]T, 0)
	data, err := os.ReadFile(path)
	if err != nil {
		return list
	}
	if err := json.Unmarshal(data, &list); err != nil {
		log.Printf("⚠️  Error leyendo %s: %v", path, err)
		return make([]T, 0)
	}
	return list
}

// ── NORMALIZACIÓN DE URL CANÓNICA ────────────────────────
func cleanCanonicalURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			raw = raw[:i]
		}
		return strings.TrimRight(raw, "/")
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	u.Host = strings.ToLower(u.Host)
	return u.String()
}

func sameURL(a, b string) bool {
	ca := cleanCanonicalURL(a)
	cb := cleanCanonicalURL(b)
	return ca != "" && ca == cb
}

// ── MERGE DE MOVIEINFO ─────
func mergeMovieInfo(dst *MovieInfo, src MovieInfo) {
	if dst.Title == "" {
		dst.Title = src.Title
	}
	if dst.URL == "" {
		dst.URL = src.URL
	}
	if dst.Background == "" {
		dst.Background = src.Background
	}
	if dst.Poster == "" {
		dst.Poster = src.Poster
	}
	if dst.TitleImage == "" {
		dst.TitleImage = src.TitleImage
	}
	if len(dst.Badges) == 0 && len(src.Badges) > 0 {
		dst.Badges = src.Badges
	}
	if dst.OriginalTitle == "" {
		dst.OriginalTitle = src.OriginalTitle
	}
	if dst.Tagline == "" {
		dst.Tagline = src.Tagline
	}
	if len(dst.Ratings) == 0 && len(src.Ratings) > 0 {
		dst.Ratings = src.Ratings
	}
	if len(dst.Categories) == 0 && len(src.Categories) > 0 {
		dst.Categories = src.Categories
	}
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if len(dst.Cast) == 0 && len(src.Cast) > 0 {
		dst.Cast = src.Cast
	}
	if len(dst.Gallery) == 0 && len(src.Gallery) > 0 {
		dst.Gallery = src.Gallery
	}
	if len(dst.ExtraInfo) == 0 && len(src.ExtraInfo) > 0 {
		dst.ExtraInfo = src.ExtraInfo
	} else if len(src.ExtraInfo) > 0 {
		if dst.ExtraInfo == nil {
			dst.ExtraInfo = make(map[string]string)
		}
		for k, v := range src.ExtraInfo {
			if _, ok := dst.ExtraInfo[k]; !ok {
				dst.ExtraInfo[k] = v
			}
		}
	}
	if len(dst.Keywords) == 0 && len(src.Keywords) > 0 {
		dst.Keywords = src.Keywords
	}
}

// ── appendOrUpdateMovie ─────
// ✅ Cambio clave: si movie.EmbedURL != "" SIEMPRE se escribe.
//
//	Ya no se exige que el existente esté vacío.
func appendOrUpdateMovie(movie MovieData) {
	storageMu.Lock()
	defer storageMu.Unlock()
	ensureDataDir()

	movie.Info.URL = cleanCanonicalURL(movie.Info.URL)

	movies := loadMovies()

	updated := false
	for i := range movies {
		if sameURL(movies[i].Info.URL, movie.Info.URL) {
			mergeMovieInfo(&movies[i].Info, movie.Info)

			// ⬇️ ANTES: if movies[i].EmbedURL == "" && movie.EmbedURL != ""
			// ⬇️ AHORA: siempre que venga uno nuevo no vacío, se guarda.
			if movie.EmbedURL != "" {
				movies[i].EmbedURL = movie.EmbedURL
			}

			updated = true
			log.Printf("🔁 Película actualizada (embed_url=%q): %s",
				movies[i].EmbedURL, movies[i].Info.URL)
			break
		}
	}
	if !updated {
		movies = append(movies, movie)
		log.Printf("➕ Nueva película agregada (embed_url=%q): %s",
			movie.EmbedURL, movie.Info.URL)
	}

	saveMovies(movies)
	log.Printf("💾 Lista de películas: %d total (→ %s)", len(movies), moviesFile)
}

// ── MERGE DE SERIES ─────
func mergeSeriesInfo(dst *SeriesInfo, src SeriesInfo) {
	if dst.Title == "" {
		dst.Title = src.Title
	}
	if dst.URL == "" {
		dst.URL = src.URL
	}
	if dst.Background == "" {
		dst.Background = src.Background
	}
	if dst.Poster == "" {
		dst.Poster = src.Poster
	}
	if dst.TitleImage == "" {
		dst.TitleImage = src.TitleImage
	}
	if len(dst.Badges) == 0 && len(src.Badges) > 0 {
		dst.Badges = src.Badges
	}
	if dst.OriginalTitle == "" {
		dst.OriginalTitle = src.OriginalTitle
	}
	if dst.Tagline == "" {
		dst.Tagline = src.Tagline
	}
	if len(dst.Ratings) == 0 && len(src.Ratings) > 0 {
		dst.Ratings = src.Ratings
	}
	if len(dst.Categories) == 0 && len(src.Categories) > 0 {
		dst.Categories = src.Categories
	}
	if dst.Description == "" {
		dst.Description = src.Description
	}
	if len(dst.Cast) == 0 && len(src.Cast) > 0 {
		dst.Cast = src.Cast
	}
	if len(dst.Gallery) == 0 && len(src.Gallery) > 0 {
		dst.Gallery = src.Gallery
	}
	if len(dst.ExtraInfo) == 0 && len(src.ExtraInfo) > 0 {
		dst.ExtraInfo = src.ExtraInfo
	} else if len(src.ExtraInfo) > 0 {
		if dst.ExtraInfo == nil {
			dst.ExtraInfo = make(map[string]string)
		}
		for k, v := range src.ExtraInfo {
			if _, ok := dst.ExtraInfo[k]; !ok {
				dst.ExtraInfo[k] = v
			}
		}
	}
	if len(dst.Keywords) == 0 && len(src.Keywords) > 0 {
		dst.Keywords = src.Keywords
	}
}

// ── MERGE DE EPISODIOS ─────
// ✅ Clave primaria: Number. Fallback: URL. (Antes TODOS los episodios
//
//	con Number=="" colisionaban en la misma clave y sólo se actualizaba uno.)
//
// ✅ EmbedURL se escribe SIEMPRE que el nuevo venga no vacío.
func mergeEpisodes(dst, src []Episode) []Episode {
	keyOf := func(e Episode) string {
		if e.Number != "" {
			return "n:" + e.Number
		}
		if e.URL != "" {
			return "u:" + cleanCanonicalURL(e.URL)
		}
		return ""
	}

	byKey := make(map[string]int, len(dst))
	for i := range dst {
		k := keyOf(dst[i])
		if k != "" {
			byKey[k] = i
		}
	}

	for _, e := range src {
		k := keyOf(e)
		if k == "" {
			dst = append(dst, e)
			continue
		}
		if idx, ok := byKey[k]; ok {
			if dst[idx].Title == "" {
				dst[idx].Title = e.Title
			}
			if dst[idx].URL == "" {
				dst[idx].URL = e.URL
			}
			// ⬇️ ANTES: if dst[idx].EmbedURL == "" && e.EmbedURL != ""
			// ⬇️ AHORA: siempre que el nuevo venga no vacío.
			if e.EmbedURL != "" {
				dst[idx].EmbedURL = e.EmbedURL
			}
		} else {
			dst = append(dst, e)
			byKey[k] = len(dst) - 1
		}
	}
	return dst
}

func mergeSeasons(dst, src []Season) []Season {
	bySeason := make(map[string]int, len(dst))
	for i := range dst {
		bySeason[dst[i].SeasonNumber] = i
	}
	for _, s := range src {
		if idx, ok := bySeason[s.SeasonNumber]; ok {
			dst[idx].Episodes = mergeEpisodes(dst[idx].Episodes, s.Episodes)
		} else {
			dst = append(dst, s)
			bySeason[s.SeasonNumber] = len(dst) - 1
		}
	}
	return dst
}

func appendOrUpdateSeries(series SeriesData) {
	storageMu.Lock()
	defer storageMu.Unlock()
	ensureDataDir()

	series.Info.URL = cleanCanonicalURL(series.Info.URL)

	allSeries := loadSeries()

	updated := false
	for i := range allSeries {
		if sameURL(allSeries[i].Info.URL, series.Info.URL) {
			mergeSeriesInfo(&allSeries[i].Info, series.Info)
			allSeries[i].Seasons = mergeSeasons(allSeries[i].Seasons, series.Seasons)
			updated = true
			log.Printf("🔁 Serie actualizada: %s", allSeries[i].Info.URL)
			break
		}
	}
	if !updated {
		allSeries = append(allSeries, series)
		log.Printf("➕ Nueva serie agregada: %s", series.Info.URL)
	}

	saveSeries(allSeries)
	log.Printf("💾 Lista de series: %d total (→ %s)", len(allSeries), seriesFile)
}
