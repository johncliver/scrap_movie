package main

import (
	"log"
	"os"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

const repairMaxAttempts = 2

func runRepair(page *rod.Page, mode int) {
	log.Printf("🔧 Reparación de embeds — modo: %s", repairModeName(mode))
	log.Printf("   Intentos máximos por item: %d", repairMaxAttempts)

	fixed, failed := 0, 0
	var failedURLs []string

	if mode == 1 || mode == 3 {
		log.Println("\n════════════ 🎬 PELÍCULAS ════════════")
		f, fl := repairMovies(page)
		fixed += f
		failed += len(fl)
		failedURLs = append(failedURLs, fl...)
	}

	if mode == 2 || mode == 3 {
		log.Println("\n════════════ 📺 SERIES / ANIMES / DORAMAS ════════════")
		f, fl := repairSeries(page)
		fixed += f
		failed += len(fl)
		failedURLs = append(failedURLs, fl...)
	}

	bar := strings.Repeat("═", 55)
	log.Println("\n" + bar)
	log.Printf("📊 REPORTE FINAL DE REPARACIÓN")
	log.Printf("   ✅ Reparados:  %d", fixed)
	log.Printf("   ❌ Fallidos:   %d", failed)
	if len(failedURLs) > 0 {
		log.Printf("\n⚠️  URLs fallidas (%d):", len(failedURLs))
		for _, u := range failedURLs {
			log.Printf("   - %s", u)
		}
		_ = os.WriteFile("repair-report.txt", []byte(strings.Join(failedURLs, "\n")), 0644)
		log.Printf("\n📝 Lista completa guardada en repair-report.txt")
	}
	log.Println(bar)
}

func repairModeName(m int) string {
	switch m {
	case 1:
		return "solo películas"
	case 2:
		return "solo series/animes/doramas"
	default:
		return "ambas"
	}
}

func repairMovies(page *rod.Page) (fixed int, failedURLs []string) {
	movies := loadMovies()
	var pending []int
	for i, mv := range movies {
		if mv.EmbedURL == "" {
			pending = append(pending, i)
		}
	}
	log.Printf("📊 %d/%d películas sin embed", len(pending), len(movies))
	if len(pending) == 0 {
		log.Println("✅ No hay películas sin embed")
		return 0, nil
	}

	for n, idx := range pending {
		mv := movies[idx]
		log.Printf("[%d/%d] 🎬 %s", n+1, len(pending), mv.Info.Title)

		if st, ok := probeStatusHTTP(mv.Info.URL); ok && st == 404 {
			log.Printf("   ⚠️  URL muerta (404), se omite")
			failedURLs = append(failedURLs, mv.Info.URL)
			continue
		}

		embed := tryGetMovieEmbed(page, mv.Info.URL)
		if embed != "" {
			movies[idx].EmbedURL = embed
			saveMovies(movies)
			publishToSite()
			log.Printf("   ✅ Reparada")
			fixed++
		} else {
			log.Printf("   ❌ No se pudo reparar tras %d intentos", repairMaxAttempts)
			failedURLs = append(failedURLs, mv.Info.URL)
		}
	}
	return
}

// repairSeries recorre los 3 archivos: series, animes y doramas.
func repairSeries(page *rod.Page) (fixed int, failedURLs []string) {
	for _, spec := range []struct{ path, kind string }{
		{seriesFile, "series"},
		{animesFile, "anime"},
		{doramasFile, "dorama"},
	} {
		log.Printf("\n📁 Reparando %s (%s)", spec.path, spec.kind)
		f, fl := repairSeriesFile(page, spec.path, spec.kind)
		fixed += f
		failedURLs = append(failedURLs, fl...)
	}
	return
}

func repairSeriesFile(page *rod.Page, path, kind string) (fixed int, failedURLs []string) {
	series := loadSeriesFrom(path)
	log.Printf("📊 %d %s en %s", len(series), kind, path)
	if len(series) == 0 {
		return
	}

	type epRef struct{ sIdx, epIdx int }

	for si := range series {
		s := &series[si]
		var pending []epRef
		for sIdx := range s.Seasons {
			for epIdx := range s.Seasons[sIdx].Episodes {
				if s.Seasons[sIdx].Episodes[epIdx].EmbedURL == "" {
					pending = append(pending, epRef{sIdx, epIdx})
				}
			}
		}
		if len(pending) == 0 {
			continue
		}
		log.Printf("\n📺 %s: %d episodios sin embed", s.Info.Title, len(pending))

		if st, ok := probeStatusHTTP(s.Info.URL); ok && st == 404 {
			log.Printf("   ⚠️  Serie muerta (404), saltando %d episodios", len(pending))
			for range pending {
				failedURLs = append(failedURLs, s.Info.URL)
			}
			continue
		}

		for n, ref := range pending {
			ep := &series[si].Seasons[ref.sIdx].Episodes[ref.epIdx]
			seasonNum := series[si].Seasons[ref.sIdx].SeasonNumber
			log.Printf("[%d/%d] T%sE%s", n+1, len(pending), seasonNum, ep.Number)

			if st, ok := probeStatusHTTP(ep.URL); ok && st == 404 {
				log.Printf("   ⚠️  URL muerta (404), se omite")
				failedURLs = append(failedURLs, ep.URL)
				continue
			}

			embed := tryGetEpisodeEmbed(page, ep.URL)
			if embed != "" {
				ep.EmbedURL = embed
				saveSeriesTo(path, series)
				publishToSite()
				log.Printf("   ✅ Reparado")
				fixed++
			} else {
				log.Printf("   ❌ No se pudo reparar tras %d intentos", repairMaxAttempts)
				failedURLs = append(failedURLs, ep.URL)
			}
		}
	}
	return
}

func tryGetMovieEmbed(page *rod.Page, movieURL string) string {
	for attempt := 1; attempt <= repairMaxAttempts; attempt++ {
		if attempt > 1 {
			log.Printf("   🔄 Reintento %d/%d", attempt, repairMaxAttempts)
			time.Sleep(3 * time.Second)
		}
		if err := navigateSafe(page, movieURL, 45*time.Second); err != nil {
			log.Printf("   ⚠️  Error navegando: %v", err)
			continue
		}
		waitLoadSafe(page, 20*time.Second)
		time.Sleep(1 * time.Second)
		clickTab(page, "reproductores")
		embed := extractPlayerEmbedURL(page, 20*time.Second)
		if embed != "" {
			return embed
		}
	}
	return ""
}

func tryGetEpisodeEmbed(page *rod.Page, epURL string) string {
	for attempt := 1; attempt <= repairMaxAttempts; attempt++ {
		if attempt > 1 {
			log.Printf("   🔄 Reintento %d/%d", attempt, repairMaxAttempts)
			time.Sleep(3 * time.Second)
		}
		embed := extractEpisodeEmbedURL(page, epURL)
		if embed != "" {
			return embed
		}
	}
	return ""
}