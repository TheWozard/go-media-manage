// Package sponsorblock fetches crowdsourced skip segments for YouTube videos
// from the SponsorBlock API (https://wiki.sponsor.ajay.app/w/API_Docs).
package sponsorblock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const baseURL = "https://sponsor.ajay.app/api/skipSegments"

// DefaultCategories are the segment types removed when trimming ad breaks,
// intros and endings.
var DefaultCategories = []string{"sponsor", "selfpromo", "interaction", "intro", "outro"}

// Segment is one skip range for a video, in seconds.
type Segment struct {
	Start      float64
	End        float64
	Category   string
	ActionType string
}

type apiSegment struct {
	Segment    [2]float64 `json:"segment"`
	Category   string     `json:"category"`
	ActionType string     `json:"actionType"`
}

type Client struct {
	httpClient *http.Client
}

func New() *Client {
	return &Client{httpClient: &http.Client{Timeout: 30 * time.Second}}
}

// Segments returns the skip segments for videoID in the given categories.
// A video with no submitted segments returns an empty slice and no error.
func (c *Client) Segments(videoID string, categories []string) ([]Segment, error) {
	cats, err := json.Marshal(categories)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Set("videoID", videoID)
	q.Set("categories", string(cats))

	req, err := http.NewRequest(http.MethodGet, baseURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "go-media-manage")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		// The API answers 404 when nothing has been submitted for the video.
		return nil, nil
	default:
		return nil, fmt.Errorf("sponsorblock: %s for video %s", resp.Status, videoID)
	}

	var raw []apiSegment
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("sponsorblock: decoding response: %w", err)
	}

	segs := make([]Segment, 0, len(raw))
	for _, r := range raw {
		segs = append(segs, Segment{
			Start:      r.Segment[0],
			End:        r.Segment[1],
			Category:   r.Category,
			ActionType: r.ActionType,
		})
	}
	return segs, nil
}
