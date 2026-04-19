package youtube

import (
	"bytes"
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
	"strings"
	"time"
)

var httpClient = &http.Client{
	Timeout: 2 * time.Minute,
}

var downloadClient = &http.Client{
	Timeout: 5 * time.Minute,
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
		URL     string `json:"url"`
		Type    string `json:"type"`
		Bitrate string `json:"bitrate"`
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

// DownloadAndConvert downloads the audio from a YouTube video, converts it to MP3 using ffmpeg, and returns the file as an attachment.
func DownloadAndConvert(videoId string, host string) (string, string, error) {
	data, err := fetchVideoData(videoId, host)

	if err != nil {
		return "", "", err
	}

	var audioStreams []struct {
		URL     string
		Bitrate string
	}

	for _, s := range data.AdaptiveFormats {
		if strings.HasPrefix(s.Type, "audio/webm") {
			audioStreams = append(audioStreams, struct {
				URL     string
				Bitrate string
			}{s.URL, s.Bitrate})
		}
	}

	if len(audioStreams) == 0 {
		return "", "", fmt.Errorf("no audio streams found")
	}

	sort.Slice(audioStreams, func(i, j int) bool {
		return len(audioStreams[i].Bitrate) > len(audioStreams[j].Bitrate) ||
			(len(audioStreams[i].Bitrate) == len(audioStreams[j].Bitrate) && audioStreams[i].Bitrate > audioStreams[j].Bitrate)
	})

	rawURL, err := url.Parse(audioStreams[0].URL)

	if err != nil {
		return "", "", fmt.Errorf("failed to parse stream url: %v", err)
	}

	query := rawURL.Query()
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

	tempWebm := filepath.Join(tempDir, fmt.Sprintf("%s.webm", videoId))
	tempMp3 := filepath.Join(tempDir, fmt.Sprintf("%s.mp3", videoId))

	out, err := os.Create(tempWebm)

	if err != nil {
		return "", "", fmt.Errorf("failed to create temp file: %v", err)
	}

	defer out.Close()

	req, _ := http.NewRequest("GET", proxiedURL.String(), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:149.0) Gecko/20100101 Firefox/149.0")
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

	out.Close()

	cmd := exec.Command("ffmpeg", "-y", "-i", tempWebm, "-vn", "-ab", "192k", "-ar", "44100", "-f", "mp3", tempMp3)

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
