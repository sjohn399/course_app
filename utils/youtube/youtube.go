// Package youtube fetches playlist contents from the YouTube Data API v3 so
// they can be imported as lecture records. It deliberately returns plain
// structs (not db types) to avoid an import cycle with the db package.
package youtube

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"google.golang.org/api/option"
	youtubeapi "google.golang.org/api/youtube/v3"
)

// privacyStatusDeleted is the privacyStatus the API reports for a playlist item
// whose underlying video has been deleted/removed. It is not part of the
// documented enum (public/unlisted/private) but is what the API returns in
// practice for videos that no longer exist. Private videos report "private" and
// are kept.
const privacyStatusDeleted = "privacyStatusUnspecified"

// Video is the subset of a playlist item we import as a lecture.
type Video struct {
	// VideoId is the stable YouTube video id, used to match a video to an
	// existing lecture when re-syncing a playlist.
	VideoId     string
	Title       string
	Description string
	// EmbedURL is the iframe-embeddable URL (https://www.youtube.com/embed/<id>)
	// used as a media frame's video src.
	EmbedURL string
}

// PlaylistInfo is the playlist-level metadata used to seed a course.
type PlaylistInfo struct {
	Title        string
	Description  string
	ChannelTitle string
	ThumbnailURL string
}

// ParsePlaylistID accepts either a bare playlist id or any YouTube URL that
// carries one in its `list` query parameter and returns the id.
func ParsePlaylistID(input string) (string, error) {
	input = strings.TrimSpace(input)

	if input == "" {
		return "", errors.New("a playlist url or id is required")
	}

	// A full watch/playlist URL carries the id in its ?list=... parameter.
	if strings.Contains(input, "/") || strings.Contains(input, "?") {
		u, err := url.Parse(input)

		if err != nil {
			return "", err
		}

		if id := u.Query().Get("list"); id != "" {
			return id, nil
		}

		return "", errors.New("no playlist id (list parameter) found in the url")
	}

	return input, nil
}

// FetchPlaylistInfo returns the playlist's own metadata (title, description,
// channel, thumbnail), used to seed the course a playlist is imported into.
func FetchPlaylistInfo(ctx context.Context, apiKey string, playlistID string) (PlaylistInfo, error) {
	service, err := youtubeapi.NewService(ctx, option.WithAPIKey(apiKey))

	if err != nil {
		return PlaylistInfo{}, err
	}

	resp, err := service.Playlists.List([]string{"snippet"}).Id(playlistID).Do()

	if err != nil {
		return PlaylistInfo{}, fmt.Errorf("fetching playlist info: %w", err)
	}

	if len(resp.Items) == 0 || resp.Items[0].Snippet == nil {
		return PlaylistInfo{}, fmt.Errorf("playlist %q not found", playlistID)
	}

	snippet := resp.Items[0].Snippet

	return PlaylistInfo{
		Title:        snippet.Title,
		Description:  snippet.Description,
		ChannelTitle: snippet.ChannelTitle,
		ThumbnailURL: bestThumbnail(snippet.Thumbnails),
	}, nil
}

// bestThumbnail returns the highest-resolution thumbnail url available.
func bestThumbnail(t *youtubeapi.ThumbnailDetails) string {
	if t == nil {
		return ""
	}

	for _, thumb := range []*youtubeapi.Thumbnail{t.Maxres, t.Standard, t.High, t.Medium, t.Default} {
		if thumb != nil && thumb.Url != "" {
			return thumb.Url
		}
	}

	return ""
}

// FetchPlaylistVideos returns every video in the playlist, in playlist order,
// paging through the YouTube Data API as needed.
func FetchPlaylistVideos(ctx context.Context, apiKey string, playlistID string) ([]Video, error) {
	service, err := youtubeapi.NewService(ctx, option.WithAPIKey(apiKey))

	if err != nil {
		return nil, err
	}

	videos := make([]Video, 0)
	pageToken := ""

	for {
		call := service.PlaylistItems.
			List([]string{"snippet", "status"}).
			PlaylistId(playlistID).
			MaxResults(50)

		if pageToken != "" {
			call = call.PageToken(pageToken)
		}

		resp, err := call.Do()

		if err != nil {
			return nil, fmt.Errorf("fetching playlist items: %w", err)
		}

		for _, item := range resp.Items {
			if item.Snippet == nil || item.Snippet.ResourceId == nil {
				continue
			}

			// Skip deleted videos (their embed would be dead) but keep private
			// videos, which report a "private" privacy status.
			if item.Status != nil && item.Status.PrivacyStatus == privacyStatusDeleted {
				continue
			}

			videoId := item.Snippet.ResourceId.VideoId

			videos = append(videos, Video{
				VideoId:     videoId,
				Title:       item.Snippet.Title,
				Description: item.Snippet.Description,
				EmbedURL:    "https://www.youtube.com/embed/" + videoId,
			})
		}

		if resp.NextPageToken == "" {
			break
		}

		pageToken = resp.NextPageToken
	}

	return videos, nil
}
