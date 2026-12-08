package main

import (
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

var slugRe = regexp.MustCompile(`/serie/([^/?#]+)`)

// seriesSlug extrae "la-emperatriz-divorciada" de la URL de la serie.
func seriesSlug(url string) string {
	if m := slugRe.FindStringSubmatch(url); m != nil {
		return m[1]
	}
	return ""
}

// nextNum "10" → "11".
func nextNum(n string) string {
	i, err := strconv.Atoi(strings.TrimSpace(n))
	if err != nil {
		return n
	}
	return strconv.Itoa(i + 1)
}

// probeStatus navega a url y devuelve el status HTTP del documento principal.
// Devuelve 0 si no se pudo determinar.
func probeStatus(page *rod.Page, url string) int {
	if err := navigateSafe(page, url, 30*time.Second); err != nil {
		return 0
	}
	waitLoadSafe(page, 15*time.Second)

	res, err := page.Eval(`() => {
		const n = performance.getEntriesByType('navigation')[0];
		if (n && typeof n.responseStatus === 'number' && n.responseStatus > 0) {
			return n.responseStatus;
		}
		// Fallback si responseStatus no está disponible
		const t = (document.title || '').toLowerCase();
		if (t.includes('404') || t.includes('no encontrad') ||
		    t.includes('not found') || t.includes('página no')) return 404;
		return 200;
	}`)
	if err != nil {
		return 0
	}
	return int(res.Value.Int())
}

// seriesHasNewEpisodes comprueba si, tras el último episodio guardado,
// existe otro en la misma temporada o el primero de la siguiente.
func seriesHasNewEpisodes(page *rod.Page, s SeriesData) bool {
	slug := seriesSlug(s.Info.URL)
	if slug == "" || len(s.Seasons) == 0 {
		return true
	}
	lastSeason := s.Seasons[len(s.Seasons)-1]
	if len(lastSeason.Episodes) == 0 {
		return true
	}
	lastEp := lastSeason.Episodes[len(lastSeason.Episodes)-1]

	// exists: intenta HTTP, cae al navegador si es ambiguo.
	exists := func(u string) bool {
		if st, ok := probeStatusHTTP(u); ok {
			return st >= 200 && st < 300
		}
		st := probeStatus(page, u) // navegación de respaldo
		return st >= 200 && st < 300
	}

	nextEp := fmt.Sprintf("%s/serie/%s/temporada-%s/episodio-%s",
		siteBase, slug, lastSeason.SeasonNumber, nextNum(lastEp.Number))
	if exists(nextEp) {
		log.Printf("   ➕ Nuevo episodio detectado: %s", nextEp)
		return true
	}

	nextSeason := fmt.Sprintf("%s/serie/%s/temporada-%s/episodio-1",
		siteBase, slug, nextNum(lastSeason.SeasonNumber))
	if exists(nextSeason) {
		log.Printf("   ➕ Nueva temporada detectada: %s", nextSeason)
		return true
	}
	return false
}
