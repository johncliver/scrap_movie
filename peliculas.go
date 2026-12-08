package main

import (
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
)

type MovieCastMember struct {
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
	Cast          []MovieCastMember `json:"cast"`
	Gallery       []string          `json:"gallery"`
	ExtraInfo     map[string]string `json:"extra_info"`
	Keywords      []string          `json:"keywords"`
}

// ⚠️ Antes: M3U8Links []string  →  Ahora: EmbedURL string
type MovieData struct {
	Info     MovieInfo `json:"info"`
	EmbedURL string    `json:"embed_url"`
}

func clickTab(page *rod.Page, tabName string) bool {
	btn, err := page.Timeout(10 * time.Second).Element(`button[data-tab-btn="` + tabName + `"]`)
	if err != nil || btn == nil {
		log.Printf("   ⚠️ No se encontró el botón de pestaña %q", tabName)
		return false
	}

	_ = btn.ScrollIntoView()
	time.Sleep(200 * time.Millisecond)

	if err := btn.Timeout(5*time.Second).Click("left", 1); err != nil {
		log.Printf("   ⚠️ Clic físico falló en %q: %v. Probando JS...", tabName, err)
		_, _ = btn.Eval(`() => this.click()`)
	}

	time.Sleep(500 * time.Millisecond)
	return true
}

func scrapeMovie(page *rod.Page, url string) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("❌ Panic en scrapeMovie (recuperado): %v", r)
		}
	}()

	log.Printf("🎬 Iniciando scraping de película: %s", url)

	if err := navigateSafe(page, url, 45*time.Second); err != nil {
		log.Printf("❌ Error navegando a la película: %v", err)
		return
	}
	waitLoadSafe(page, 30*time.Second)
	time.Sleep(2 * time.Second)

	// ⚡ GUARDADO INCREMENTAL: cada bloque persiste al terminar
	info := extractMovieInfo(page)
	info.URL = url
	appendOrUpdateMovie(MovieData{Info: info, EmbedURL: ""})
	log.Println("💾 [1/5] Info principal guardada")

	log.Println("📄 [Pestaña] Información...")
	info.ExtraInfo, info.Keywords = extractMovieDetailsTab(page)
	appendOrUpdateMovie(MovieData{Info: info, EmbedURL: ""})
	log.Println("💾 [2/5] Info + detalles guardados")

	log.Println("🎭 [Pestaña] Reparto...")
	info.Cast = extractMovieCast(page)
	appendOrUpdateMovie(MovieData{Info: info, EmbedURL: ""})
	log.Println("💾 [3/5] Info + reparto guardados")

	log.Println("🖼️  [Pestaña] Galería...")
	info.Gallery = extractMovieGallery(page)
	appendOrUpdateMovie(MovieData{Info: info, EmbedURL: ""})
	log.Println("💾 [4/5] Info completa guardada")

	log.Println("🎬 Cambiando a pestaña 'Reproductores' para extraer la URL del iframe...")
	clickTab(page, "reproductores")

	log.Println("🎧 Extrayendo URL del iframe del reproductor...")
	embedURL := extractPlayerEmbedURL(page, 25*time.Second)
	if embedURL != "" {
		log.Printf("   ✅ Embed URL: %s", embedURL)
	} else {
		log.Println("   ⚠️ No se pudo extraer la URL del iframe")
	}

	appendOrUpdateMovie(MovieData{Info: info, EmbedURL: embedURL})
	log.Printf("✅ [5/5] Película finalizada (embed_url=%q)", embedURL)
}

func extractMovieInfo(page *rod.Page) MovieInfo {
	info := MovieInfo{}

	titleSelectors := []string{
		`h1.text-3xl`,
		`h1[class*="text-3xl"]`,
		`h1[class*="font-bold"][class*="leading-tight"]`,
		`h1`,
	}
	for _, sel := range titleSelectors {
		el, err := page.Timeout(3 * time.Second).Element(sel)
		if err != nil || el == nil {
			continue
		}
		txt, _ := el.Text()
		txt = strings.TrimSpace(txt)
		if txt == "" || strings.Contains(txt, ".net") || strings.Contains(txt, ".com") {
			continue
		}
		info.Title = txt
		break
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

	if el, err := page.Timeout(3 * time.Second).Element("div.flex-shrink-0 img"); err == nil && el != nil {
		src, _ := el.Attribute("src")
		if src != nil {
			info.Poster = *src
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element("img.max-h-16.max-w-xs"); err == nil && el != nil {
		src, _ := el.Attribute("src")
		if src != nil {
			info.TitleImage = *src
		}
	}

	badges, err := page.Timeout(3 * time.Second).Elements("span.badge")
	if err == nil {
		for _, b := range badges {
			txt, _ := b.Text()
			if t := strings.TrimSpace(txt); t != "" {
				info.Badges = append(info.Badges, t)
			}
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element("p.text-sm.mb-1"); err == nil && el != nil {
		info.OriginalTitle, _ = el.Text()
		info.OriginalTitle = strings.TrimSpace(info.OriginalTitle)
	}

	if el, err := page.Timeout(3 * time.Second).Element("p.text-sm.italic.mb-4"); err == nil && el != nil {
		info.Tagline, _ = el.Text()
		info.Tagline = strings.TrimSpace(info.Tagline)
	}

	ratings, err := page.Timeout(3 * time.Second).Elements("span.rating-badge")
	if err == nil {
		for _, r := range ratings {
			txt, _ := r.Text()
			if t := strings.TrimSpace(txt); t != "" {
				info.Ratings = append(info.Ratings, t)
			}
		}
	}

	cats, err := page.Timeout(3 * time.Second).Elements("div.flex.flex-wrap.gap-2.mb-5 > a")
	if err == nil {
		for _, c := range cats {
			txt, _ := c.Text()
			if t := strings.TrimSpace(txt); t != "" {
				info.Categories = append(info.Categories, t)
			}
		}
	}

	if el, err := page.Timeout(3 * time.Second).Element("p.text-sm.leading-relaxed.mb-6.max-w-2xl"); err == nil && el != nil {
		info.Description, _ = el.Text()
		info.Description = strings.TrimSpace(info.Description)
	}

	return info
}

func extractMovieDetailsTab(page *rod.Page) (map[string]string, []string) {
	details := make(map[string]string)
	var keywords []string

	if !clickTab(page, "informacion") {
		return details, keywords
	}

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

		if key == "" || val == "" {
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
			} else {
				keywords = strings.Fields(val)
			}
			continue
		}

		details[key] = val
	}

	log.Printf("   ✅ Información: %d campos, %d palabras clave", len(details), len(keywords))
	return details, keywords
}

func extractMovieCast(page *rod.Page) []MovieCastMember {
	var cast []MovieCastMember

	if !clickTab(page, "reparto") {
		return cast
	}

	cards, err := page.Timeout(8 * time.Second).Elements(`div[data-tab-panel="reparto"] .cast-card, .cast-card`)
	if err != nil {
		log.Printf("   ⚠️ No se encontraron tarjetas de reparto: %v", err)
		return cast
	}

	for _, card := range cards {
		member := MovieCastMember{}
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
		if role, e := card.Element("p.text-xs.mt-0.5"); e == nil && role != nil {
			member.Character, _ = role.Text()
			member.Character = strings.TrimSpace(member.Character)
		}
		if member.Name != "" {
			cast = append(cast, member)
		}
	}

	log.Printf("   ✅ Reparto: %d personas", len(cast))
	return cast
}

func extractMovieGallery(page *rod.Page) []string {
	var gallery []string

	if !clickTab(page, "galeria") {
		return gallery
	}

	items, err := page.Timeout(8 * time.Second).Elements(`.gallery-grid img`)
	if err != nil {
		log.Printf("   ⚠️ No se encontraron imágenes en Galería: %v", err)
		return gallery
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
