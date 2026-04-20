package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var httpClient = &http.Client{
	Timeout: 2 * time.Minute,
}

type VideoData struct {
	VideoId         string   `json:"videoId"`
	Title           string   `json:"title"`
	Author          string   `json:"author"`
	AuthorId        string   `json:"authorId"`
	AuthorURL       string   `json:"authorUrl"`
	AuthorVerified  bool     `json:"authorVerified"`
	Description     string   `json:"description"`
	Published       int64    `json:"published"`
	PublishedText   string   `json:"publishedText"`
	ViewCount       int64    `json:"viewCount"`
	LikeCount       int64    `json:"likeCount"`
	Genre           string   `json:"genre"`
	LengthSeconds   int      `json:"lengthSeconds"`
	Keywords        []string `json:"keywords"`
	VideoThumbnails []struct {
		Quality string `json:"quality"`
		URL     string `json:"url"`
		Width   int    `json:"width"`
		Height  int    `json:"height"`
	} `json:"videoThumbnails"`
	AdaptiveFormats []struct {
		URL        string `json:"url"`
		Type       string `json:"type"`
		Bitrate    string `json:"bitrate"`
		Xtags      string `json:"xtags"`
		AudioTrack *struct {
			Id             string `json:"id"`
			Name           string `json:"name"`
			AudioIsDefault bool   `json:"audioIsDefault"`
		} `json:"audioTrack,omitempty"`
	} `json:"adaptiveFormats"`
}

// fetchVideoData fetches video data from the Invidious API.
func fetchVideoData(videoId string, host string) (*VideoData, error) {
	apiURL := fmt.Sprintf("https://%s/api/v1/videos/%s", host, videoId)

	resp, err := httpClient.Get(apiURL)

	if err != nil {
		return nil, fmt.Errorf("failed to fetch api data: %v", err)
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("api returned status %d", resp.StatusCode)
	}

	var data VideoData

	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to decode json: %v", err)
	}

	return &data, nil
}

func GetVideoInfo(videoId string, host string) (*VideoData, error) {
	return fetchVideoData(videoId, host)
}

func parseAudioURL(u string, xtags string) (string, bool) {
	lang := ""
	isOriginal := false

	if xtags != "" {
		parts := strings.Split(xtags, ":")

		for _, p := range parts {
			if strings.HasPrefix(p, "lang=") {
				lang = strings.TrimPrefix(p, "lang=")
			}

			if p == "acont=original" {
				isOriginal = true
			}
		}
	}

	if lang == "" {
		rawURL, err := url.Parse(u)

		if err == nil {
			xt := rawURL.Query().Get("xtags")

			if xt != "" {
				parts := strings.Split(xt, ":")

				for _, p := range parts {
					if strings.HasPrefix(p, "lang=") {
						lang = strings.TrimPrefix(p, "lang=")
					}

					if p == "acont=original" {
						isOriginal = true
					}
				}
			}
		}
	}

	if lang == "" && xtags == "" && !strings.Contains(u, "xtags=") {
		isOriginal = true
	}

	return lang, isOriginal
}

// DownloadAndConvert downloads the audio from a YouTube video, converts it to MP3 using ffmpeg, and returns the file as an attachment.
func DownloadAndConvert(videoId string, host string, preferredLang string) (string, string, error) {
	data, err := fetchVideoData(videoId, host)

	if err != nil {
		return "", "", err
	}

	type audioStream struct {
		URL        string
		Lang       string
		Type       string
		Bitrate    int
		IsOriginal bool
	}

	var audioStreams []audioStream

	for _, s := range data.AdaptiveFormats {
		if strings.HasPrefix(s.Type, "audio/") {
			lang, isOrig := parseAudioURL(s.URL, s.Xtags)

			if s.AudioTrack != nil {
				if s.AudioTrack.Id != "" {
					lang = s.AudioTrack.Id
				}
				if s.AudioTrack.AudioIsDefault {
					isOrig = true
				}
			}

			bitrate, err := strconv.Atoi(s.Bitrate)

			if err != nil {
				continue
			}

			audioStreams = append(audioStreams, audioStream{
				URL:        s.URL,
				Bitrate:    bitrate,
				Lang:       lang,
				Type:       s.Type,
				IsOriginal: isOrig,
			})
		}
	}

	if len(audioStreams) == 0 {
		return "", "", fmt.Errorf("no audio streams found")
	}

	var selectedStream *audioStream

	if preferredLang != "" {
		for _, s := range audioStreams {
			if strings.EqualFold(s.Lang, preferredLang) || strings.HasPrefix(strings.ToLower(s.Lang), strings.ToLower(preferredLang)) {
				if selectedStream == nil || s.Bitrate > selectedStream.Bitrate {
					selectedStream = &s
				}
			}
		}

		if selectedStream == nil {
			return "", "", fmt.Errorf("no audio stream for the language")
		}
	}

	sort.Slice(audioStreams, func(i, j int) bool {
		return audioStreams[i].Bitrate > audioStreams[j].Bitrate
	})

	if selectedStream == nil {
		for i := range audioStreams {
			if audioStreams[i].IsOriginal {
				selectedStream = &audioStreams[i]

				break
			}
		}
	}

	if selectedStream == nil {
		selectedStream = &audioStreams[0]
	}

	ext := ".webm"

	if strings.Contains(selectedStream.Type, "mp4") || strings.Contains(selectedStream.Type, "m4a") {
		ext = ".m4a"
	}

	rawURL, err := url.Parse(selectedStream.URL)

	if err != nil {
		return "", "", fmt.Errorf("failed to parse stream url: %v", err)
	}

	query := rawURL.Query()

	var contentLength int64

	if clenStr := query.Get("clen"); clenStr != "" {
		fmt.Sscanf(clenStr, "%d", &contentLength)
	}

	query.Set("host", rawURL.Host)
	query.Set("cpn", "")

	proxiedURL := url.URL{
		Scheme:   "https",
		Host:     host,
		Path:     "/companion/videoplayback",
		RawQuery: query.Encode(),
	}

	tempDir := "temp_downloads"

	os.MkdirAll(tempDir, 0755)

	tempWebm := filepath.Join(tempDir, fmt.Sprintf("%s%s", videoId, ext))
	tempMp3 := filepath.Join(tempDir, fmt.Sprintf("%s.mp3", videoId))

	out, err := os.Create(tempWebm)

	if err != nil {
		return "", "", fmt.Errorf("failed to create temp file: %v", err)
	}

	defer out.Close()

	if contentLength > 512*1024 {
		chunkSize := contentLength / int64(workersCount)

		var wg sync.WaitGroup

		ctx, cancel := context.WithCancel(context.Background())

		defer cancel()

		errCh := make(chan error, workersCount)

		for i := 0; i < workersCount; i++ {
			start := int64(i) * chunkSize
			end := start + chunkSize - 1

			if i == workersCount-1 {
				end = contentLength - 1
			}

			wg.Add(1)

			taskChan <- downloadTask{
				ctx:     ctx,
				url:     proxiedURL.String(),
				videoId: videoId,
				host:    host,
				start:   start,
				end:     end,
				out:     out,
				errCh:   errCh,
				wg:      &wg,
				cancel:  cancel,
			}
		}

		wg.Wait()

		close(errCh)

		if len(errCh) > 0 {
			out.Close()

			os.Remove(tempWebm)

			return "", "", <-errCh
		}

	} else {
		req, _ := http.NewRequest("GET", proxiedURL.String(), nil)

		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
		req.Header.Set("Referer", fmt.Sprintf("https://%s/watch?v=%s", host, videoId))

		downloadResp, err := downloadClient.Do(req)

		if err != nil {
			return "", "", fmt.Errorf("failed to download stream: %v", err)
		}

		defer downloadResp.Body.Close()

		if downloadResp.StatusCode != http.StatusOK {
			return "", "", fmt.Errorf("download returned status %d", downloadResp.StatusCode)
		}

		_, err = io.Copy(out, downloadResp.Body)

		if err != nil {
			return "", "", fmt.Errorf("failed to save stream: %v", err)
		}
	}

	out.Close()

	if info, err := os.Stat(tempWebm); err != nil || info.Size() == 0 {
		os.Remove(tempWebm)

		return "", "", fmt.Errorf("downloaded file is empty or missing")
	}

	cmd := exec.Command("ffmpeg", "-y", "-i", tempWebm, "-vn", "-ab", "192k", "-ar", "44100", "-threads", "0", "-f", "mp3", tempMp3)

	if output, err := cmd.CombinedOutput(); err != nil {
		os.Remove(tempWebm)

		return "", "", fmt.Errorf("ffmpeg failed: %v, output: %s", err, string(output))
	}

	os.Remove(tempWebm)

	safeTitle := regexp.MustCompile(`[\\/*?:"<>|]`).ReplaceAllString(data.Title, "")

	if safeTitle == "" {
		safeTitle = videoId
	}

	return tempMp3, safeTitle, nil
}

// GetThumbnail downloads the best thumbnail and optionally crops+resizes it (based off the center of the image).
func GetThumbnail(videoId string, invidiousHost string, w, h int) ([]byte, error) {
	data, err := fetchVideoData(videoId, invidiousHost)

	if err != nil {
		return nil, err
	}

	var thumbnailURL string

	for _, q := range []string{"maxres", "maxresdefault", "sddefault", "high"} {
		for _, t := range data.VideoThumbnails {
			if t.Quality == q {
				thumbnailURL = t.URL

				break
			}
		}

		if thumbnailURL != "" {
			break
		}
	}

	if thumbnailURL == "" {
		return nil, fmt.Errorf("no suitable thumbnail found")
	}

	imgResp, err := httpClient.Get(thumbnailURL)

	if err != nil {
		return nil, fmt.Errorf("failed to download thumbnail: %v", err)
	}

	defer imgResp.Body.Close()

	if imgResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("thumbnail download returned status %d", imgResp.StatusCode)
	}

	img, _, err := image.Decode(imgResp.Body)

	if err != nil {
		return nil, fmt.Errorf("failed to decode image: %v", err)
	}

	if w > 0 && h > 0 {
		img = cropAndResize(img, w, h)
	}

	var buf bytes.Buffer

	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		return nil, fmt.Errorf("failed to encode jpeg: %v", err)
	}

	return buf.Bytes(), nil
}

func cropAndResize(img image.Image, targetW, targetH int) image.Image {
	bounds := img.Bounds()

	srcW := bounds.Dx()
	srcH := bounds.Dy()

	cropW := srcW
	cropH := srcW * targetH / targetW

	if cropH > srcH {
		cropH = srcH
		cropW = srcH * targetW / targetH
	}

	offsetX := (srcW - cropW) / 2
	offsetY := (srcH - cropH) / 2

	result := image.NewNRGBA(image.Rect(0, 0, targetW, targetH))

	for y := 0; y < targetH; y++ {
		srcY := bounds.Min.Y + offsetY + y*cropH/targetH

		for x := 0; x < targetW; x++ {
			srcX := bounds.Min.X + offsetX + x*cropW/targetW

			result.Set(x, y, img.At(srcX, srcY))
		}
	}

	return result
}
