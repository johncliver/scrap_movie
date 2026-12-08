package main

import (
	"bufio"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

func runCategoryPages(page *rod.Page, category string, startPage, endPage int, reader *bufio.Reader) {
	log.Printf("🗂️  Scrapeando %q, páginas %d → %d", category, startPage, endPage)

	kind := KindFromCategory(category)
	destFile := SeriesFileFor(kind)
	log.Printf("📁 kind=%q → %s", kind, destFile)

	doneMovies := map[string]bool{}
	for _, mv := range loadMovies() {
		if mv.EmbedURL != "" {
			doneMovies[cleanCanonicalURL(mv.Info.URL)] = true
		}
	}
	seriesByURL := map[string]SeriesData{}
	for _, sv := range loadSeriesFrom(destFile) {
		seriesByURL[cleanCanonicalURL(sv.Info.URL)] = sv
	}
	log.Printf("📊 Ya en JSON: %d películas con embed, %d %s totales",
		len(doneMovies), len(seriesByURL), kind)

	totalNew, totalSkip := 0, 0

	for p := startPage; p <= endPage; p++ {
		pageURL := siteBase + "/" + category
		if p > 1 {
			pageURL += "?page=" + strconv.Itoa(p)
		}

		log.Printf("\n╔════════════════════════════════════════")
		log.Printf("║ 📄 Página %d/%d: %s", p, endPage, pageURL)
		log.Printf("╚════════════════════════════════════════")

		if err := navigateSafe(page, pageURL, 45*time.Second); err != nil {
			log.Printf("❌ Error navegando: %v", err)
			break
		}
		waitLoadSafe(page, 30*time.Second)
		time.Sleep(2 * time.Second)

		movies, series := collectLinks(page)
		if len(movies) == 0 && len(series) == 0 {
			log.Printf("🛑 Sin enlaces en esta página — fin del contenido")
			break
		}
		log.Printf("🔎 %d películas, %d series en esta página", len(movies), len(series))

		pageNew, pageSkip := 0, 0

		for i := len(movies) - 1; i >= 0; i-- {
			u := movies[i]
			key := cleanCanonicalURL(u)
			if doneMovies[key] {
				pageSkip++
				continue
			}
			log.Printf("🎬 [%d/%d] %s", i+1, len(movies), u)
			scrapeMovie(page, u)
			doneMovies[key] = true
			pageNew++
			publishToSite()
		}

		for i := len(series) - 1; i >= 0; i-- {
			u := series[i]
			key := cleanCanonicalURL(u)
			if existing, ok := seriesByURL[key]; ok {
				if !seriesHasNewEpisodes(page, existing) {
					log.Printf("⏭️  Sin episodios nuevos: %s", u)
					pageSkip++
					continue
				}
				log.Printf("🔄 Episodios nuevos detectados: %s", u)
			}
			log.Printf("📺 [%d/%d] %s", i+1, len(series), u)
			scrapeSeries(page, u, kind)
			seriesByURL = map[string]SeriesData{}
			for _, sv := range loadSeriesFrom(destFile) {
				seriesByURL[cleanCanonicalURL(sv.Info.URL)] = sv
			}
			pageNew++
			publishToSite()
		}

		totalNew += pageNew
		totalSkip += pageSkip
		log.Printf("✅ Página %d: %d nuevos, %d omitidos (acumulado: %d nuevos)",
			p, pageNew, pageSkip, totalNew)

		if p < endPage {
			var msg string
			if pageNew == 0 {
				msg = fmt.Sprintf("\nℹ️  Sin nuevos en pág %d. ¿Continuar a pág %d? [S/n]: ", p, p+1)
			} else {
				msg = fmt.Sprintf("\n➡️  ¿Continuar a pág %d? [S/n]: ", p+1)
			}
			fmt.Print(msg)
			resp, _ := reader.ReadString('\n')
			resp = strings.ToLower(strings.TrimSpace(resp))
			if resp == "n" || resp == "no" {
				log.Printf("⏹️  Detenido por el usuario en página %d", p)
				break
			}
		}
	}

	log.Printf("\n╔════════════════════════════════════════")
	log.Printf("║ 🏁 SCRAPING DE %s COMPLETADO", strings.ToUpper(category))
	log.Printf("║    Nuevos:   %d", totalNew)
	log.Printf("║    Omitidos: %d", totalSkip)
	log.Printf("╚════════════════════════════════════════")
}