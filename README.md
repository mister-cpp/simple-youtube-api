# Lightweight YouTube API

Golang service that allows you to download audio from YouTube videos using [Invidious](https://invidious.io/) as a backend (proxy).

Developed and used by me for a self-hosted music player. 

## Features

- Download audio streams from YouTube without direct interaction with Google servers. Ensuring we don't need to care about PO tokens or saving cookies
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

### Usage

To download a video or song as MP3, use the `/download` endpoint with a YouTube video ID:

```
GET http://localhost:8082/download?id=VIDEO_ID
```

Example:
`http://localhost:8082/download?id=dQw4w9WgXcQ`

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