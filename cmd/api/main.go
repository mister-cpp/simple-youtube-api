package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"simple-youtube-api/internal/youtube"
	"strconv"
	"time"
)

func main() {
	invidiousHost := os.Getenv("INVIDIOUS_HOST")

	if invidiousHost == "" {
		log.Fatalf("Missing INVIDIOUS_HOST")
	}

	port := os.Getenv("PORT")

	if port == "" {
		log.Fatalf("Missing PORT")
	}

	numWorkersStr := os.Getenv("NUM_WORKERS")
	numWorkers, _ := strconv.Atoi(numWorkersStr)

	if numWorkers <= 0 || numWorkers > 32 {
		log.Fatalf("Invalid pool count (it can only be from 1 to 32)")
	}

	youtube.InitWorkerPool(numWorkers)

	http.HandleFunc("/download", handleDownload(invidiousHost))
	http.HandleFunc("/info", handleInfo(invidiousHost))
	http.HandleFunc("/thumbnail", handleThumbnail(invidiousHost))

	server := &http.Server{
		Addr:         ":" + port,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 10 * time.Minute,
		IdleTimeout:  60 * time.Second,
	}

	log.Printf("api listening at port :%s", port)

	if err := server.ListenAndServe(); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}

func handleDownload(invidiousHost string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		videoId := r.URL.Query().Get("id")

		if videoId == "" {
			http.Error(w, "missing video id", http.StatusBadRequest)

			return
		}

		lang := r.URL.Query().Get("lang")

		log.Printf("processing download for video ID: %s (lang: %s)", videoId, lang)

		mp3Path, title, err := youtube.DownloadAndConvert(videoId, invidiousHost, lang)

		if err != nil {
			log.Printf("error: %v", err)

			http.Error(w, fmt.Sprintf("internal error: %v", err), http.StatusInternalServerError)

			return
		}

		file, err := os.Open(mp3Path)

		if err != nil {
			http.Error(w, "failed to open result file", http.StatusInternalServerError)

			return
		}

		defer file.Close()
		defer os.Remove(mp3Path)

		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.mp3\"", title))

		io.Copy(w, file)
	}
}

func handleInfo(invidiousHost string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		videoId := r.URL.Query().Get("id")

		if videoId == "" {
			http.Error(w, "missing video id", http.StatusBadRequest)

			return
		}

		log.Printf("fetching info for video ID: %s", videoId)

		info, err := youtube.GetVideoInfo(videoId, invidiousHost)

		if err != nil {
			log.Printf("error: %v", err)

			http.Error(w, "internal error", http.StatusInternalServerError)

			return
		}

		w.Header().Set("Content-Type", "application/json")

		json.NewEncoder(w).Encode(info)
	}
}

func handleThumbnail(invidiousHost string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		videoId := r.URL.Query().Get("id")

		if videoId == "" {
			http.Error(w, "missing video id", http.StatusBadRequest)

			return
		}

		var targetW, targetH int

		if wStr := r.URL.Query().Get("w"); wStr != "" {
			if _, err := fmt.Sscanf(wStr, "%d", &targetW); err != nil || targetW <= 0 {
				http.Error(w, "invalid w", http.StatusBadRequest)

				return
			}
		}

		if hStr := r.URL.Query().Get("h"); hStr != "" {
			if _, err := fmt.Sscanf(hStr, "%d", &targetH); err != nil || targetH <= 0 {
				http.Error(w, "invalid h", http.StatusBadRequest)

				return
			}
		}

		if (targetW > 0) != (targetH > 0) {
			http.Error(w, "both w and h are required together", http.StatusBadRequest)

			return
		}

		log.Printf("generating thumbnail for video ID: %s (%dx%d)", videoId, targetW, targetH)

		imgData, err := youtube.GetThumbnail(videoId, invidiousHost, targetW, targetH)

		if err != nil {
			log.Printf("error: %v", err)

			http.Error(w, "internal error", http.StatusInternalServerError)

			return
		}

		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(imgData)))

		w.Write(imgData)
	}
}
