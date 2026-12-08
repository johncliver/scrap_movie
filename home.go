package main

import (
	"fmt"
	"log"
	"regexp"
	"time"

	"github.com/go-rod/rod"
)

var itemRe = regexp.MustCompile(`^https?://(?:www\.)?sololatino\.net/(pelicula|serie)/([^/?#]+)`)

func collectLinks(page *rod.Page) (movies, series []string) {
	for i := 0; i < 6; i++ {
		_, _ = page.Eval(`() => window.scrollTo(0, document.body.scrollHeight)`)
		time.Sleep(700 * time.Millisecond)
	}
	res, err := page.Eval(`() => [...document.querySelectorAll('a[href]')].map(a => a.href)`)
	if err != nil {
		log.Printf("⚠️  No se pudieron leer los enlaces: %v", err)
		return
	}
	seen := map[string]bool{}
	for _, h := range res.Value.Arr() {
		m := itemRe.FindStringSubmatch(h.Str())
		if m == nil {
			continue
		}
		u := siteBase + "/" + m[1] + "/" + m[2]
		if seen[u] {
			continue
		}
		seen[u] = true
		if m[1] == "pelicula" {
			movies = append(movies, u)
		} else {
			series = append(series, u)
		}
	}
	return
}

func collectListing(page *rod.Page, path string, pages int) (movies, series []string) {
	seen := map[string]bool{}
	for p := 1; p <= pages; p++ {
		u := siteBase + path
		if p > 1 {
			u += fmt.Sprintf("?page=%d", p)
		}
		if err := navigateSafe(page, u, 45*time.Second); err != nil {
			break
		}
		waitLoadSafe(page, 30*time.Second)
		time.Sleep(2 * time.Second)
		mm, ss := collectLinks(page)
		added := 0
		for _, x := range mm {
			if !seen[x] {
				seen[x] = true
				movies = append(movies, x)
				added++
			}
		}
		for _, x := range ss {
			if !seen[x] {
				seen[x] = true
				series = append(series, x)
				added++
			}
		}
		log.Printf("📃 %s página %d: %d enlaces nuevos", path, p, added)
		if added == 0 {
			break
		}
	}
	return
}

func merge(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range append(a, b...) {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func runHome(page *rod.Page) {
	log.Println("🏠 Leyendo enlaces de la portada...")
	homeMovies, homeSeries := collectLinks(page)

	log.Println("🎬 Primera página de /peliculas...")
	pm, _ := collectListing(page, "/peliculas", 1)
	movies := merge(homeMovies, pm)
	log.Printf("🔎 %d películas para procesar", len(movies))

	doneMovies := map[string]bool{}
	for _, mv := range loadMovies() {
		if mv.EmbedURL != "" {
			doneMovies[cleanCanonicalURL(mv.Info.URL)] = true
		}
	}

	for i := len(movies) - 1; i >= 0; i-- {
		key := cleanCanonicalURL(movies[i])
		if doneMovies[key] {
			log.Printf("⏭️  Película ya registrada, se omite: %s", movies[i])
			continue
		}
		scrapeMovie(page, movies[i])
		doneMovies[key] = true
		publishToSite()
	}

	// La portada mezcla series/animes/doramas → van a series.json por defecto
	processSeriesList(page, homeSeries, "series")

	for _, cat := range []struct {
		path string
		kind string
	}{
		{"/series", "series"},
		{"/animes", "anime"},
		{"/doramas", "dorama"},
	} {
		log.Printf("📺 Primera página de %s...", cat.path)
		_, ss := collectListing(page, cat.path, 1)
		processSeriesList(page, ss, cat.kind)
	}
}

func processSeriesList(page *rod.Page, urls []string, kind string) {
	if len(urls) == 0 {
		return
	}
	destFile := SeriesFileFor(kind)
	log.Printf("🗂️  %s → %s (%d urls)", kind, destFile, len(urls))

	byURL := map[string]SeriesData{}
	for _, sv := range loadSeriesFrom(destFile) {
		byURL[cleanCanonicalURL(sv.Info.URL)] = sv
	}

	for i := len(urls) - 1; i >= 0; i-- {
		u := urls[i]
		key := cleanCanonicalURL(u)
		if existing, ok := byURL[key]; ok {
			if !seriesHasNewEpisodes(page, existing) {
				log.Printf("⏭️  Sin episodios nuevos: %s", u)
				continue
			}
			log.Printf("🔄 Episodios nuevos: %s", u)
		}
		scrapeSeries(page, u, kind)
		byURL = map[string]SeriesData{}
		for _, sv := range loadSeriesFrom(destFile) {
			byURL[cleanCanonicalURL(sv.Info.URL)] = sv
		}
		publishToSite()
	}
}

// storedEmbeds busca en los 3 archivos (para no re-scrapear embeds ya guardados).
func storedEmbeds(url string) map[string]string {
	out := map[string]string{}
	for _, f := range []string{seriesFile, animesFile, doramasFile} {
		for _, s := range loadSeriesFrom(f) {
			if !sameURL(s.Info.URL, url) {
				continue
			}
			for _, se := range s.Seasons {
				for _, e := range se.Episodes {
					if e.EmbedURL != "" {
						out[cleanCanonicalURL(e.URL)] = e.EmbedURL
					}
				}
			}
		}
	}
	return out
}