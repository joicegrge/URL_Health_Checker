package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	filePath := flag.String("file", "urls.txt", "path to the input URL file")
	workers := flag.Int("workers", 4, "number of concurrent workers")
	flag.Parse()

	if *workers <= 0 {
		return fmt.Errorf("workers must be a positive number")
	}

	file, err := os.Open(*filePath)
	if err != nil {
		return fmt.Errorf("open URL file %q: %w", *filePath, err)
	}
	defer file.Close()

	var urls []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		url := strings.TrimSpace(scanner.Text())
		if url != "" {
			urls = append(urls, url)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read URL file %q: %w", *filePath, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	start := time.Now()
	results := CheckURLs(ctx, urls, *workers)
	elapsed := time.Since(start)

	up, down, timedOut := 0, 0, 0
	for _, result := range results {
		status := "UP"
		switch {
		case result.Err == nil:
			up++
			fmt.Printf("%-8s %-40s %s\n", status, result.URL, result.Duration.Round(time.Millisecond))
			continue
		case errors.Is(result.Err, context.DeadlineExceeded):
			timedOut++
			status = "TIMEOUT"
		default:
			down++
			status = "DOWN"
		}

		fmt.Printf("%-8s %s\n\t%s\n", status, result.URL, result.Err)
	}

	fmt.Printf("\nChecked %d URLs in %.2fs\n", len(results), elapsed.Seconds())
	fmt.Printf("%d up  |  %d down  |  %d timed out\n", up, down, timedOut)
	return nil
}
