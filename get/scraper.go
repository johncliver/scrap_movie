package main

import (
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const (
	BravePath = `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`

	// ❌ Antes: perfil personal (bloquea con Brave abierto, toca tus cookies)
	// BraveProfile = `C:\Users\john\AppData\Local\BraveSoftware\Brave-Browser\User Data`

	// ✅ Ahora: perfil dedicado SOLO para el scraper.
	// Brave lo crea automáticamente en el primer arranque.
	// Persiste cookies/sesión entre scrapes → menos anti-bot.
	ScraperProfile = `C:\Users\john\Desktop\scrap_movie\.brave-scraper-profile`

	LocalBase = "http://localhost:4080"
	Headless  = true
)

func clickInPage(page *rod.Page, selector string, timeout time.Duration) bool {
	el, err := page.Timeout(timeout).Search(selector)
	if err != nil || el == nil {
		return false
	}
	el.First.Eval(`function() { this.click() }`)
	return true
}

func ScrapeM3U8(embedURL string) (result []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic recuperado: %v", r)
		}
	}()

	l := launcher.New().
		UserDataDir(ScraperProfile).
		Bin(BravePath).
		Leakless(true).
		Headless(Headless).
		Set("no-sandbox").
		Set("no-first-run").
		Set("disable-blink-features", "AutomationControlled")

	controlURL, err := l.Launch()
	if err != nil {
		return nil, fmt.Errorf("no se pudo lanzar Brave (¿está abierto? ciérralo primero): %w", err)
	}
	defer l.Cleanup()

	browser := rod.New().ControlURL(controlURL)
	if err := browser.Connect(); err != nil {
		return nil, fmt.Errorf("no se pudo conectar a Brave: %w", err)
	}
	defer func() {
		defer func() { recover() }()
		_ = browser.Close()
	}()

	page := browser.MustPage("").Timeout(3 * time.Minute)
	defer func() {
		defer func() { recover() }()
		_ = page.Close()
	}()

	m3u8Ch := make(chan string, 32)

	router := page.HijackRequests()
	defer func() {
		defer func() { recover() }()
		_ = router.Stop()
	}()
	router.MustAdd("*.m3u8*", func(ctx *rod.Hijack) {
		u := ctx.Request.URL().String()
		if strings.Contains(u, ".m3u8") {
			select {
			case m3u8Ch <- u:
			default:
			}
		}
		ctx.MustLoadResponse()
	})
	go router.Run()

	go page.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
		if strings.Contains(e.Request.URL, ".m3u8") {
			select {
			case m3u8Ch <- e.Request.URL:
			default:
			}
		}
	})()

	playerURL := LocalBase + "/player?embed=" + url.QueryEscape(embedURL)
	log.Println("🌐 Navegando a", playerURL)
	if err := page.Navigate(playerURL); err != nil {
		return nil, fmt.Errorf("navegación falló: %w", err)
	}
	_ = page.WaitLoad()
	time.Sleep(8 * time.Second)

	if page.MustHasX(`//*[contains(text(), "Access denied")]`) {
		return nil, fmt.Errorf("embed69 mostró 'Access denied' → anti-bot activo")
	}

	if !clickInPage(page, ".play-button-overlay", 15*time.Second) {
		return nil, fmt.Errorf("no se encontró .play-button-overlay")
	}
	time.Sleep(7 * time.Second)

	if !clickInPage(page, ".jw-icon-display", 12*time.Second) {
		time.Sleep(5 * time.Second)
		clickInPage(page, ".jw-icon-display", 12*time.Second)
	}

	timeout := time.After(25 * time.Second)
	seen := make(map[string]bool)
loop:
	for {
		select {
		case u := <-m3u8Ch:
			if !seen[u] {
				seen[u] = true
				result = append(result, u)
			}
		case <-timeout:
			break loop
		}
	}

	if len(result) == 0 {
		return nil, fmt.Errorf("no se interceptó ninguna URL .m3u8")
	}
	return result, nil
}
