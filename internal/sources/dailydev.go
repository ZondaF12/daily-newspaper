package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/zondaf12/daily-newspaper/internal/env"
)

const dailyDevPopularURL = "https://api.daily.dev/public/v1/feeds/popular?limit=30"

// DailyDev reads daily.dev's trending posts through its public API.
type DailyDev struct {
	token string
}

func NewDailyDev() DailyDev {
	return DailyDev{token: env.String("DAILYDEV_TOKEN", "")}
}

func (DailyDev) Name() string { return "daily.dev" }

type dailyDevResponse struct {
	Data []struct {
		Title      string `json:"title"`
		URL        string `json:"url"`
		Summary    string `json:"summary"`
		NumUpvotes int    `json:"numUpvotes"`
	} `json:"data"`
}

func (source DailyDev) Fetch(ctx context.Context) ([]Story, error) {
	if source.token == "" {
		return nil, errors.New("DAILYDEV_TOKEN is not set")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, dailyDevPopularURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+source.token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", UserAgent)

	response, err := httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("read daily.dev: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		errorBody, _ := io.ReadAll(io.LimitReader(response.Body, 500))
		return nil, fmt.Errorf("daily.dev answered %d: %s", response.StatusCode, errorBody)
	}

	var popular dailyDevResponse
	if err := json.NewDecoder(response.Body).Decode(&popular); err != nil {
		return nil, fmt.Errorf("decode daily.dev: %w", err)
	}
	var stories []Story
	for _, post := range popular.Data {
		if !isWebLink(post.URL) {
			continue
		}
		stories = append(stories, Story{
			Title:   post.Title,
			URL:     post.URL,
			Site:    SiteOf(post.URL),
			Sources: []string{source.Name()},
			Score:   post.NumUpvotes,
			Summary: post.Summary,
		})
	}
	return stories, nil
}
