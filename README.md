# Lightweight YouTube API

Golang service that allows you to download audio from YouTube videos using [Invidious](https://invidious.io/) as a backend (proxy).

Developed and used by me for a self-hosted music player. 

## Features

- Download audio streams from YouTube and YouTube music without direct interaction with Google servers. Ensuring we don't need to care about PO tokens or saving cookies
- Automatic conversion to MP3 using `ffmpeg`.
- Configurable Invidious instance support.

## Prerequisites

- [Docker](https://www.docker.com/) and [Docker Compose](https://docs.docker.com/compose/)

## Getting Started

### Using Docker Compose

The easiest way to run the service is using Docker Compose:

```bash
docker-compose up -d
```
or
```bash
make up
```

The API will be available at `http://localhost:8082`.

## API Endpoints

### `GET /download`

Downloads the audio from a YouTube video, converts it to MP3, using ffmpeg.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `id`      | Yes      | YouTube video ID |
| `lang`    | No       | Preferred audio language code (e.g., `ru`, `en`). |

**Response:** `audio/mpeg` attachment

**Note on Audio Selection:** Service automatically prioritizes "Original" audio. If a `lang` is specified, it will try to find that specific language, if no such track is present, the endpoint will return an error.

---

### `GET /info`

Returns video metadata from the Invidious API as JSON.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `id`      | Yes      | YouTube video ID |

**Response:** `application/json`

<details>
<summary>Example response</summary>

```json
{
  "videoId": "dQw4w9WgXcQ",
  "title": "Rick Astley - Never Gonna Give You Up (Official Video) (4K Remaster)",
  "author": "Rick Astley",
  "authorId": "UCuAXFkgsw1L7xaCfnd5JJOw",
  "authorUrl": "/channel/UCuAXFkgsw1L7xaCfnd5JJOw",
  "authorVerified": true,
  "description": "The official video for “Never Gonna Give You Up”...", 
  "published": 1256342400,
  "publishedText": "16 years ago",
  "viewCount": 1764037580,
  "likeCount": 18948217,
  "genre": "Music",
  "lengthSeconds": 214,
  "keywords": [
    "..."
  ],
  "videoThumbnails": [
    "..."
  ],
  "adaptiveFormats": [
    "..."
  ]
}
```

</details>

---

### `GET /thumbnail`

Returns the highest-quality thumbnail for a video as a JPEG image. Optionally center-crops and resizes it to the specified dimensions.

| Parameter | Required | Description |
|-----------|----------|-------------|
| `id`      | Yes      | YouTube video ID |
| `w`       | No       | Target width |
| `h`       | No       | Target height |

**Response:** `image/jpeg`

---

### Error Responses

All endpoints return plain-text errors with appropriate HTTP status codes:

| Status | Meaning |
|--------|---------|
| `400`  | Missing or invalid query parameters |
| `500`  | Internal error (Invidious unavailable, ffmpeg failure, etc.) |


## Configuration

The service is configured via environment variables (set in `docker-compose.yml`):

| Variable | Description | Default |
|----------|-------------|---------|
| `INVIDIOUS_HOST` | Hostname of the Invidious instance. | Required |
| `PORT` | The port the service will listen on. | Required |
| `NUM_WORKERS` | Global pool for concurrent download threads. Range: 1-32. | Required |

Setting `NUM_WORKERS` to a higher value significantly improves download speed, however it increases strain and connection count, which may lead to a block by the API. If the speed matters i recommend you to read the Self-Hosting section 

## Invidious Instances

This project relies on the Invidious API to fetch video info and steams. When you need to change the host modify the INVIDIOUS_HOST variable

### Finding a Provider
Public Invidious instances are maintained by the community. You can find a list of public instances and their current status at (make sure the provider supports api):
**[https://api.invidious.io/](https://api.invidious.io/)**

### Self-Hosting
For better performance and reliability, i recommended to **self-host your own Invidious instance**. Visit the [Invidious Documentation](https://docs.invidious.io/installation/) for setup instructions.

### Please do not abuse public instances
Public instances are provided for free by volunteers. Excessive use can lead to your IP being banned or the instance becoming unavailable for others. If you plan on using this service frequently, please:
1. Use your own self-hosted Invidious instance.
2. Rotate between different public instances.
3. Support the maintainers of the instances you use.

## Disclaimer

This tool is provided **as-is** for personal and educational use only. I am **not responsible or liable** for how you choose to use it. Downloading copyrighted content without the permission of the rights holder may violate copyright laws in your jurisdiction. By using this software, you agree that any legal consequences arising from its misuse — including but not limited to piracy, copyright infringement, or violation of TOS — are **fully your responsibility**. Use it at your own risk.
