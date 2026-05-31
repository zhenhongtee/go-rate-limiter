package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	var (
		baseURL     = flag.String("url", "http://localhost:8080/limited", "protected endpoint URL")
		algorithm   = flag.String("algorithm", "fixed_window", "algorithm to test")
		key         = flag.String("key", "loadgen", "rate limit key")
		requests    = flag.Int("requests", 30, "total requests")
		concurrency = flag.Int("concurrency", 6, "concurrent workers")
		limit       = flag.Int("limit", 10, "allowed requests per window")
		window      = flag.Duration("window", 5*time.Second, "rate limit window")
		burst       = flag.Int("burst", 0, "burst capacity; defaults to limit")
	)
	flag.Parse()

	if *burst == 0 {
		*burst = *limit
	}

	client := &http.Client{Timeout: 3 * time.Second}
	jobs := make(chan int)
	var allowed atomic.Int64
	var denied atomic.Int64
	var failed atomic.Int64
	var mu sync.Mutex
	statusCounts := make(map[int]int)
	var firstError string

	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				status, err := hit(client, *baseURL, *key, *algorithm, *limit, *window, *burst)
				if err != nil {
					failed.Add(1)
					mu.Lock()
					if firstError == "" {
						firstError = err.Error()
					}
					mu.Unlock()
					continue
				}
				mu.Lock()
				statusCounts[status]++
				mu.Unlock()
				switch status {
				case http.StatusOK:
					allowed.Add(1)
				case http.StatusTooManyRequests:
					denied.Add(1)
				default:
					failed.Add(1)
				}
			}
		}()
	}

	for i := 0; i < *requests; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	fmt.Printf("algorithm=%s requests=%d concurrency=%d limit=%d window=%s burst=%d\n", *algorithm, *requests, *concurrency, *limit, window.String(), *burst)
	fmt.Printf("allowed=%d denied=%d failed=%d duration=%s\n", allowed.Load(), denied.Load(), failed.Load(), time.Since(start).Round(time.Millisecond))
	fmt.Printf("status_counts=%v\n", statusCounts)
	if firstError != "" {
		fmt.Printf("first_error=%s\n", firstError)
	}
}

func hit(client *http.Client, baseURL string, key string, algorithm string, limit int, window time.Duration, burst int) (int, error) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return 0, err
	}
	q := u.Query()
	q.Set("key", key)
	q.Set("algorithm", algorithm)
	q.Set("limit", fmt.Sprintf("%d", limit))
	q.Set("window_ms", fmt.Sprintf("%d", window.Milliseconds()))
	q.Set("burst", fmt.Sprintf("%d", burst))
	u.RawQuery = q.Encode()

	resp, err := client.Get(u.String())
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}
