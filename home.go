package main

import (
	"fmt"
	"log"
	"regexp"
	"time"

	"github.com/go-rod/rod"
)

var itemRe = regexp.MustCompile(`^https?://(?:www\.)?sololatino\.net/(pelicula|serie)/([^/?#]+)`)

// collectLinks lee la página actual y devuelve URLs de películas y series.
// Los enlaces de episodios (/serie/x/temporada-1/episodio-2) cuentan como la serie x.
func collectLinks(page *rod.Page) (movies, series []string) {
	for i := 0; i < 6; i++ { // scroll para activar contenido perezoso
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

// collectListing recorre /peliculas o /series con ?page=N y se detiene
// cuando una página no aporta enlaces nuevos.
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
	movies, series := collectLinks(page)
	log.Println("🎬 Primera página de /peliculas...")
	m, _ := collectListing(page, "/peliculas", 1)
	log.Println("📺 Primera página de /series...")
	_, s := collectListing(page, "/series", 1)
	movies, series = merge(movies, m), merge(series, s)
	log.Printf("🔎 %d películas y %d series para procesar", len(movies), len(series))

	done := map[string]bool{}
	for _, mv := range loadMovies() {
		if mv.EmbedURL != "" {
			done[cleanCanonicalURL(mv.Info.URL)] = true
		}
	}

	// Orden inverso: lo primero de la portada queda al final del JSON (= más reciente).
	// Cada título se guarda y se publica en site/ apenas termina.
	for i := len(movies) - 1; i >= 0; i-- {
		if done[cleanCanonicalURL(movies[i])] {
			continue
		}
		scrapeMovie(page, movies[i])
		publishToSite()
	}
	for i := len(series) - 1; i >= 0; i-- {
		scrapeSeries(page, series[i]) // omite episodios que ya tienen embed
		publishToSite()
	}
}

// storedEmbeds devuelve los embed ya guardados de una serie (URL de episodio → embed).
func storedEmbeds(url string) map[string]string {
	out := map[string]string{}
	for _, s := range loadSeries() {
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
	return out
}
