package main

import (
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

type SeriesCastMember = MovieCastMember

type SeriesInfo struct {
	Title         string             `json:"title"`
	URL           string             `json:"url"`
	Background    string             `json:"background"`
	Poster        string             `json:"poster"`
	TitleImage    string             `json:"title_image"`
	Badges        []string           `json:"badges"`
	OriginalTitle string             `json:"original_title"`
	Tagline       string             `json:"tagline"`
	Ratings       []string           `json:"ratings"`
	Categories    []string           `json:"categories"`
	Description   string             `json:"description"`
	Cast          []SeriesCastMember `json:"cast"`
	Gallery       []string           `json:"gallery"`
	ExtraInfo     map[string]string  `json:"extra_info"`
	Keywords      []string           `json:"keywords"`
}

type Episode struct {
	Number   string `json:"number"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	EmbedURL string `json:"embed_url"`
}

type Season struct {
	SeasonNumber string    `json:"season_number"`
	Episodes     []Episode `json:"episodes"`
}

type SeriesData struct {
	Info    SeriesInfo `json:"info"`
	Seasons []Season   `json:"seasons"`
}

// scrapeSeries recibe el `kind` para saber a qué archivo guardar
// (series.json / animes.json / doramas.json).
func scrapeSeries(page *rod.Page, url, kind string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("❌ Panic en scrapeSeries (recuperado): %v", r)
		}
	}()

	log.Printf("📺 Scraping [%s] → %s", kind, SeriesFileFor(kind))

	if err := navigateSafe(page, url, 45*time.Second); err != nil {
		log.Printf("❌ Error navegando: %v", err)
		return
	}
	waitLoadSafe(page, 30*time.Second)
	time.Sleep(2 * time.Second)

	// ⚡ GUARDADO INCREMENTAL tras cada bloque de info
	log.Println("📸 Extrayendo información principal...")
	info := extractSeriesInfo(page, url)
	appendOrUpdateSeriesTo(SeriesData{Info: info}, kind) // primera vez: merge completo
	log.Println("💾 [1/5] Info principal guardada")

	log.Println("📄 [Pestaña] Información...")
	info.ExtraInfo, info.Keywords = extractSeriesDetailsTab(page)
	if info.OriginalTitle == "" {
		if v, ok := info.ExtraInfo["Título original"]; ok {
			info.OriginalTitle = v
		}
	}
	updateSeriesInPlace(SeriesData{Info: info}, kind)
	log.Println("💾 [2/5] Info + detalles guardados")

	log.Println("🎭 [Pestaña] Reparto...")
	info.Cast = extractSeriesCast(page)
	updateSeriesInPlace(SeriesData{Info: info}, kind)
	log.Println("💾 [3/5] Info + reparto guardados")

	log.Println("🖼️  [Pestaña] Galería...")
	info.Gallery = extractSeriesGallery(page)
	updateSeriesInPlace(SeriesData{Info: info}, kind)
	log.Println("💾 [4/5] Info completa guardada")

	log.Println("📺 [Pestaña] Episodios...")
	seasons := extractEpisodesList(page, info.Title)
	// Guardamos la lista de episodios (con sus URLs, sin embeds aún)
	updateSeriesInPlace(SeriesData{Info: info, Seasons: seasons}, kind)
	log.Println("💾 [5/5] Lista de episodios guardada (sin embeds)")

	known := storedEmbeds(url)
	for sIdx := range seasons {
		for eIdx := range seasons[sIdx].Episodes {
			ep := &seasons[sIdx].Episodes[eIdx]
			if v := known[cleanCanonicalURL(ep.URL)]; v != "" {
				ep.EmbedURL = v
				// Persistir el embed ya conocido (por si faltaba en JSON)
				updateSeriesInPlace(SeriesData{Info: info, Seasons: seasons[:sIdx+1]}, kind)
				continue
			}
			log.Printf("\n▶️  T%s - Ep %s (%s)",
				seasons[sIdx].SeasonNumber, ep.Number, ep.URL)
			ep.EmbedURL = extractEpisodeEmbedURL(page, ep.URL)
			// ⚡ GUARDADO INMEDIATO tras CADA episodio
			updateSeriesInPlace(SeriesData{Info: info, Seasons: seasons[:sIdx+1]}, kind)
			log.Printf("   💾 Episodio T%sE%s guardado al instante",
				seasons[sIdx].SeasonNumber, ep.Number)
		}
	}
	// Guardado final con todas las temporadas completas
	updateSeriesInPlace(SeriesData{Info: info, Seasons: seasons}, kind)
	log.Println("💾 Serie completa guardada")
}

func extractSeriesInfo(page *rod.Page, url string) SeriesInfo {
	info := SeriesInfo{URL: url}

	if el, err := page.Timeout(3 * time.Second).Element("h1.sr-only"); err == nil && el != nil {
		info.Title, _ = el.Text()
		info.Title = strings.TrimSpace(info.Title)
	}
	if info.Title == "" {
		if el, err := page.Timeout(3 * time.Second).Element("h1"); err == nil && el != nil {
			info.Title, _ = el.Text()
			info.Title = strings.TrimSpace(info.Title)
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element(".detail-hero__bg"); err == nil && el != nil {
		style, _ := el.Attribute("style")
		if style != nil {
			re := regexp.MustCompile(`url\(['"]?([^'")]+)['"]?\)`)
			matches := re.FindStringSubmatch(*style)
			if len(matches) > 1 {
				info.Background = matches[1]
			}
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element(`div.flex-shrink-0 img`); err == nil && el != nil {
		src, _ := el.Attribute("src")
		if src != nil {
			info.Poster = *src
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element("img.max-w-xs.mb-3"); err == nil && el != nil {
		src, _ := el.Attribute("src")
		if src != nil {
			info.TitleImage = *src
		}
	}

	badges, err := page.Timeout(3 * time.Second).Elements(".flex.flex-wrap.gap-2.mb-3.items-center > span")
	if err == nil {
		for _, b := range badges {
			txt, _ := b.Text()
			if t := strings.TrimSpace(txt); t != "" {
				info.Badges = append(info.Badges, t)
			}
		}
	}

	ratings, err := page.Timeout(3 * time.Second).Elements(".rating-badge")
	if err == nil {
		for _, r := range ratings {
			txt, _ := r.Text()
			if t := strings.TrimSpace(txt); t != "" {
				t = strings.Join(strings.Fields(t), " ")
				info.Ratings = append(info.Ratings, t)
			}
		}
	}

	cats, err := page.Timeout(3 * time.Second).Elements(`div.flex.flex-wrap.items-center.gap-3 a[href*="/genero/"]`)
	if err != nil || len(cats) == 0 {
		cats, err = page.Timeout(3 * time.Second).Elements(`a[href*="/genero/"]`)
	}
	if err == nil {
		for _, c := range cats {
			txt, _ := c.Text()
			if t := strings.TrimSpace(txt); t != "" {
				info.Categories = append(info.Categories, t)
			}
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element("p.text-sm.leading-relaxed.mb-5.max-w-2xl"); err == nil && el != nil {
		info.Description, _ = el.Text()
		info.Description = strings.TrimSpace(info.Description)
	}
	if info.Description == "" {
		if el, err := page.Timeout(3 * time.Second).Element("p.text-sm.leading-relaxed.max-w-2xl"); err == nil && el != nil {
			info.Description, _ = el.Text()
			info.Description = strings.TrimSpace(info.Description)
		}
	}

	return info
}

func extractSeriesDetailsTab(page *rod.Page) (map[string]string, []string) {
	details := make(map[string]string)
	var keywords []string

	btn, err := page.Timeout(10 * time.Second).Element(`button[data-tab-btn="informacion"]`)
	if err != nil || btn == nil {
		log.Println("   ⚠️ No se encontró el botón de pestaña 'Información'")
		return details, keywords
	}

	_ = btn.ScrollIntoView()
	time.Sleep(300 * time.Millisecond)
	if err := btn.Timeout(5*time.Second).Click("left", 1); err != nil {
		_, _ = btn.Eval(`() => this.click()`)
	}
	time.Sleep(1 * time.Second)

	panelSel := `div[data-tab-panel="informacion"] .detail-field`
	fields, err := page.Timeout(8 * time.Second).Elements(panelSel)
	if err != nil {
		log.Printf("   ⚠️ No se encontraron campos en Información: %v", err)
		return details, keywords
	}

	for _, field := range fields {
		var key, val string
		if dt, e := field.Element("dt"); e == nil && dt != nil {
			key, _ = dt.Text()
			key = strings.TrimSpace(key)
		}
		if dd, e := field.Element("dd"); e == nil && dd != nil {
			val, _ = dd.Text()
			val = strings.TrimSpace(val)
		}

		if key == "" {
			continue
		}

		if strings.EqualFold(key, "Palabras clave") {
			spans, e := field.Elements("dd span")
			if e == nil && len(spans) > 0 {
				for _, s := range spans {
					txt, _ := s.Text()
					if t := strings.TrimSpace(txt); t != "" {
						keywords = append(keywords, t)
					}
				}
			} else if val != "" {
				keywords = strings.Fields(val)
			}
			continue
		}

		if val != "" {
			details[key] = val
		}
	}

	log.Printf("   ✅ Información: %d campos, %d palabras clave", len(details), len(keywords))
	return details, keywords
}

func extractSeriesCast(page *rod.Page) []SeriesCastMember {
	var cast []SeriesCastMember

	btn, err := page.Timeout(10 * time.Second).Element(`button[data-tab-btn="reparto"]`)
	if err != nil || btn == nil {
		log.Println("   ⚠️ No se encontró el botón de pestaña 'Reparto'")
		return cast
	}

	_ = btn.ScrollIntoView()
	time.Sleep(300 * time.Millisecond)
	if err := btn.Timeout(5*time.Second).Click("left", 1); err != nil {
		_, _ = btn.Eval(`() => this.click()`)
	}
	time.Sleep(1 * time.Second)

	cards, err := page.Timeout(8 * time.Second).Elements(`.cast-card`)
	if err != nil {
		log.Printf("   ⚠️ No se encontraron tarjetas de reparto: %v", err)
		return cast
	}

	for _, card := range cards {
		member := SeriesCastMember{}
		if img, e := card.Element("img"); e == nil && img != nil {
			src, _ := img.Attribute("src")
			if src != nil {
				member.Image = *src
			}
		}
		if name, e := card.Element("p.text-xs.font-semibold"); e == nil && name != nil {
			member.Name, _ = name.Text()
			member.Name = strings.TrimSpace(member.Name)
		}
		if char, e := card.Element(`p.text-xs[style]`); e == nil && char != nil {
			member.Character, _ = char.Text()
			member.Character = strings.TrimSpace(member.Character)
		} else if char, e := card.Element(`p.text-xs.text-gray-400`); e == nil && char != nil {
			member.Character, _ = char.Text()
			member.Character = strings.TrimSpace(member.Character)
		}
		if member.Name != "" {
			cast = append(cast, member)
		}
	}

	log.Printf("   ✅ Reparto: %d personas", len(cast))
	return cast
}

func extractSeriesGallery(page *rod.Page) []string {
	var gallery []string

	btn, err := page.Timeout(10 * time.Second).Element(`button[data-tab-btn="galeria"]`)
	if err != nil || btn == nil {
		log.Println("   ⚠️ No se encontró el botón de pestaña 'Galería'")
		return gallery
	}

	_ = btn.ScrollIntoView()
	time.Sleep(300 * time.Millisecond)
	if err := btn.Timeout(5*time.Second).Click("left", 1); err != nil {
		_, _ = btn.Eval(`() => this.click()`)
	}
	time.Sleep(1 * time.Second)

	items, err := page.Timeout(8 * time.Second).Elements(`.gallery-item img`)
	if err != nil || len(items) == 0 {
		items, err = page.Timeout(5 * time.Second).Elements(`.gallery-grid img`)
		if err != nil {
			log.Printf("   ⚠️ No se encontraron imágenes en Galería: %v", err)
			return gallery
		}
	}

	for _, item := range items {
		src, _ := item.Attribute("src")
		if src != nil && *src != "" {
			gallery = append(gallery, *src)
		}
	}

	log.Printf("   ✅ Galería: %d imágenes", len(gallery))
	return gallery
}

func extractEpisodesList(page *rod.Page, seriesTitle string) []Season {
	var seasons []Season

	btn, err := page.Timeout(10 * time.Second).Element(`button[data-tab-btn="episodios"]`)
	if err == nil && btn != nil {
		_ = btn.ScrollIntoView()
		time.Sleep(300 * time.Millisecond)
		if err := btn.Timeout(5*time.Second).Click("left", 1); err != nil {
			_, _ = btn.Eval(`() => this.click()`)
		}
		time.Sleep(1 * time.Second)
	}

	seasonSelect, err := page.Timeout(5 * time.Second).Element("#season-select")
	if err != nil || seasonSelect == nil {
		log.Println("   ⚠️ No se encontró el selector de temporadas.")
		return seasons
	}

	options, _ := seasonSelect.Elements("option")
	for _, opt := range options {
		seasonVal, _ := opt.Attribute("value")
		if seasonVal == nil {
			continue
		}

		seasonNum := *seasonVal
		log.Printf("   📂 Extrayendo Temporada %s...", seasonNum)

		seasonSelect.MustSelect(seasonNum)
		time.Sleep(1 * time.Second)

		seasonData := Season{SeasonNumber: seasonNum}
		panelSelector := fmt.Sprintf(`div[data-season-panel="%s"] a.ep-item`, seasonNum)
		epLinks, err := page.Timeout(5 * time.Second).Elements(panelSelector)
		if err == nil {
			for _, epLink := range epLinks {
				ep := Episode{}
				href, _ := epLink.Attribute("href")
				if href != nil {
					ep.URL = absURL(*href)
				}
				if numEl, e := epLink.Element(".ep-num"); e == nil && numEl != nil {
					ep.Number, _ = numEl.Text()
				}
				if titleEl, e := epLink.Element("p.text-sm.font-semibold"); e == nil && titleEl != nil {
					ep.Title, _ = titleEl.Text()
				}
				if ep.URL != "" {
					seasonData.Episodes = append(seasonData.Episodes, ep)
				}
			}
		}
		seasons = append(seasons, seasonData)
	}
	return seasons
}

func extractEpisodeEmbedURL(page *rod.Page, epURL string) (embedURL string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("   ⚠️ Panic recuperado en extractEpisodeEmbedURL (%s): %v", epURL, r)
			embedURL = ""
		}
	}()

	if err := navigateSafe(page, epURL, 45*time.Second); err != nil {
		log.Printf("   ❌ Error navegando a %s: %v", epURL, err)
		return ""
	}
	waitLoadSafe(page, 20*time.Second)
	time.Sleep(500 * time.Millisecond)

	clickTab(page, "reproductores")

	log.Println("   🎧 Extrayendo URL del iframe...")
	embedURL = extractPlayerEmbedURL(page, 25*time.Second)
	if embedURL != "" {
		log.Printf("   ✅ Embed URL: %s", embedURL)
	} else {
		log.Println("   ❌ No se pudo extraer embed URL")
	}
	return
}