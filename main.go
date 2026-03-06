package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	searchURL   = "https://api.github.com/search/users"
	perPage     = 30
	inputFile   = "keywords.txt"
	outputFile  = "results.txt"
)

type SearchResponse struct {
	TotalCount int    `json:"total_count"`
	Items      []Item `json:"items"`
}

type Item struct {
	Login string `json:"login"`
	URL   string `json:"html_url"`
	Type  string `json:"type"`
}

func main() {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		fmt.Println("Warning: GITHUB_TOKEN not set. You will hit rate limits quickly.")
	}

	keywords, err := readLines(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read input file: %v\n", err)
		os.Exit(1)
	}

	out, err := os.Create(outputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create output file: %v\n", err)
		os.Exit(1)
	}
	defer out.Close()
	w := bufio.NewWriter(out)
	defer w.Flush()

	client := &http.Client{Timeout: 15 * time.Second}

	for _, kw := range keywords {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			continue
		}
		fmt.Printf("Searching for keyword: %q\n", kw)
		orgs := searchOrgs(client, token, kw)

		fmt.Fprintf(w, "=== Keyword: %s (%d results) ===\n", kw, len(orgs))
		for _, org := range orgs {
			fmt.Fprintf(w, "  %s | %s\n", org.Login, org.URL)
		}
		fmt.Fprintln(w)
	}

	fmt.Printf("Done. Results written to %s\n", outputFile)
}

// searchOrgs fetches all org results for a keyword, handling pagination and rate limits.
func searchOrgs(client *http.Client, token, keyword string) []Item {
	var all []Item
	page := 1
	attempt := 0

	for {
		items, total, retry, waitUntil := fetchPage(client, token, keyword, page)

		if retry {
			attempt++
			wait := time.Until(waitUntil)
			if wait < 0 {
				wait = 0
			}
			// Each consecutive rate limit adds an extra 30s on top of the reset time
			extra := time.Duration(attempt) * 30 * time.Second
			total_wait := wait + extra
			fmt.Printf("  Rate limited (attempt %d). Waiting %s before retrying page %d...\n",
				attempt, total_wait.Round(time.Second), page)
			time.Sleep(total_wait)
			continue // retry same page
		}

		// Successful fetch — reset the retry counter for the next page
		attempt = 0

		all = append(all, items...)
		fetched := (page-1)*perPage + len(items)
		fmt.Printf("  Fetched %d / %d orgs\n", fetched, total)

		if fetched >= total || len(items) == 0 {
			break
		}
		page++

		// Be polite between pages to avoid hammering the API
		time.Sleep(2 * time.Second)
	}

	return all
}

// fetchPage queries one page of results. Returns (items, totalCount, shouldRetry, retryAfter).
func fetchPage(client *http.Client, token, keyword string, page int) ([]Item, int, bool, time.Time) {
	params := url.Values{}
	params.Set("q", keyword+" type:org")
	params.Set("per_page", strconv.Itoa(perPage))
	params.Set("page", strconv.Itoa(page))

	req, err := http.NewRequest("GET", searchURL+"?"+params.Encode(), nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  Error building request: %v\n", err)
		return nil, 0, false, time.Time{}
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "  HTTP error: %v\n", err)
		return nil, 0, false, time.Time{}
	}
	defer resp.Body.Close()

	// Rate limit hit
	if resp.StatusCode == 429 || resp.StatusCode == 403 {
		resetAt := parseRateLimitReset(resp)
		return nil, 0, true, resetAt
	}

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "  Unexpected status %d: %s\n", resp.StatusCode, string(body))
		return nil, 0, false, time.Time{}
	}

	var result SearchResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		fmt.Fprintf(os.Stderr, "  JSON decode error: %v\n", err)
		return nil, 0, false, time.Time{}
	}

	// Filter to orgs only (extra safety, query already filters)
	var orgs []Item
	for _, item := range result.Items {
		if strings.EqualFold(item.Type, "Organization") {
			orgs = append(orgs, item)
		}
	}

	return orgs, result.TotalCount, false, time.Time{}
}

// parseRateLimitReset reads the X-RateLimit-Reset header and returns the reset time.
func parseRateLimitReset(resp *http.Response) time.Time {
	reset := resp.Header.Get("X-RateLimit-Reset")
	if reset == "" {
		// Fallback: wait 60 seconds
		return time.Now().Add(60 * time.Second)
	}
	unix, err := strconv.ParseInt(reset, 10, 64)
	if err != nil {
		return time.Now().Add(60 * time.Second)
	}
	return time.Unix(unix, 0)
}

// readLines reads non-empty lines from a file.
func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, sc.Err()
}