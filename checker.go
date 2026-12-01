package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"golang.org/x/sync/errgroup"
)

type Result struct {
	URL      string
	Status   int
	Duration time.Duration
	Err      error
}

func Check(ctx context.Context, url string) Result {
	start := time.Now()
	requestCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	request, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
	if err != nil {
		return Result{
			URL:      url,
			Duration: time.Since(start),
			Err:      fmt.Errorf("check %q: %w", url, err),
		}
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return Result{
			URL:      url,
			Duration: time.Since(start),
			Err:      fmt.Errorf("check %q: %w", url, err),
		}
	}
	defer response.Body.Close()

	return Result{
		URL:      url,
		Status:   response.StatusCode,
		Duration: time.Since(start),
	}
}

func CheckURLs(ctx context.Context, urls []string, workers int) []Result {
	results := make([]Result, len(urls))
	var g errgroup.Group
	g.SetLimit(workers)

	for i, url := range urls {
		i, url := i, url
		g.Go(func() error {
			results[i] = Check(ctx, url)
			return nil
		})
	}

	g.Wait()
	return results
}
