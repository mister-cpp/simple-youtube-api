package youtube

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

var downloadClient = &http.Client{
	Timeout: 5 * time.Minute,
}

var (
	taskChan     chan downloadTask
	workersCount int
)

type downloadTask struct {
	ctx     context.Context
	url     string
	videoId string
	host    string
	start   int64
	end     int64
	out     *os.File
	errCh   chan error
	wg      *sync.WaitGroup
	cancel  context.CancelFunc
}

// InitWorkerPool initializes the global pool of download workers.
func InitWorkerPool(numWorkers int) {
	workersCount = numWorkers
	taskChan = make(chan downloadTask, workersCount)

	for i := 0; i < workersCount; i++ {
		go worker()
	}
}

func worker() {
	for task := range taskChan {
		processTask(task)
	}
}

func processTask(task downloadTask) {
	defer task.wg.Done()

	if task.ctx.Err() != nil {
		return
	}

	req, err := http.NewRequestWithContext(task.ctx, "GET", task.url, nil)

	if err != nil {
		reportError(task, err)

		return
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Referer", fmt.Sprintf("https://%s/watch?v=%s", task.host, task.videoId))
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", task.start, task.end))

	resp, err := downloadClient.Do(req)

	if err != nil {
		reportError(task, fmt.Errorf("chunk %d-%d failed: %v", task.start, task.end, err))

		return
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		reportError(task, fmt.Errorf("unexpected status %d for chunk", resp.StatusCode))

		return
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "audio/") && !strings.HasPrefix(contentType, "video/") && !strings.HasPrefix(contentType, "application/octet-stream") {
		reportError(task, fmt.Errorf("unexpected content type for chunk: %s", contentType))
		return
	}

	buf := make([]byte, 64*1024)
	offset := task.start

	for {
		if task.ctx.Err() != nil {
			return
		}

		n, readErr := resp.Body.Read(buf)

		if n > 0 {
			_, writeErr := task.out.WriteAt(buf[:n], offset)

			if writeErr != nil {
				reportError(task, fmt.Errorf("failed to write chunk: %v", writeErr))

				return
			}

			offset += int64(n)
		}

		if readErr == io.EOF {
			break
		}

		if readErr != nil {
			reportError(task, fmt.Errorf("failed to read chunk: %v", readErr))

			return
		}
	}
}

func reportError(task downloadTask, err error) {
	select {
	case task.errCh <- err:
		task.cancel()
	default:
	}
}
