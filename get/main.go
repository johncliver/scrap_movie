package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
)

func main() {
	// Arrancar worker + scheduler en segundo plano.
	go worker()
	go scheduler()

	// UI
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(indexHTML))
	})

	// Player (iframe con Referer localhost)
	http.HandleFunc("/player", func(w http.ResponseWriter, r *http.Request) {
		embed := r.URL.Query().Get("embed")
		if embed == "" {
			http.Error(w, "falta ?embed=", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, playerHTML, html.EscapeString(embed))
	})

	// Lista de items con estado
	http.HandleFunc("/api/items", func(w http.ResponseWriter, r *http.Request) {
		items, err := AllItems()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{"items": items})
	})

	// Estado del worker
	http.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(GetStatus())
	})

	log.Println("Servidor en http://localhost:4080")
	log.Println("Worker automático: scrapea vacíos al inicio, refresca 10 min antes de expirar")
	log.Fatal(http.ListenAndServe(":4080", nil))
}
