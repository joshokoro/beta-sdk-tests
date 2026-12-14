package main

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/salable/go-sdk"
)

func main() {
	if err := refreshModelRegistry(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	apiKey := loadAPIKey()
	if apiKey == "" {
		fmt.Fprintln(os.Stderr, "set SALABLE_API_KEY or put it in .env")
		os.Exit(2)
	}

	modes := []string{"pinned", "explicit-v1", "no-version-header"}
	var reports []*report
	ctx := context.Background()
	for _, mode := range modes {
		client, probe, err := newClient(apiKey, mode)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: client: %v\n", mode, err)
			os.Exit(1)
		}
		fmt.Printf("\n== %s (client.APIVersion=%q) ==\n", mode, client.APIVersion)
		rep := runSuite(ctx, mode, client)
		rep.observedVersions = unique(probe.versions)
		rep.apiVersion = client.APIVersion
		reports = append(reports, rep)
		rep.print()
	}

	if err := compare(reports); err != nil {
		fmt.Fprintf(os.Stderr, "\n%s\n", err)
		os.Exit(1)
	}
	fmt.Println("\nPinned and explicit v1 agree, and every method was exercised.")
}

func newClient(apiKey, mode string) (*salable.Salable, *headerProbe, error) {
	probe := &headerProbe{next: http.DefaultTransport, strip: mode == "no-version-header"}
	httpClient := &http.Client{Timeout: 45 * time.Second, Transport: probe}
	opts := []salable.Option{salable.WithHTTPClient(httpClient)}
	if mode == "explicit-v1" {
		opts = append(opts, salable.WithAPIVersion("v1"))
	}
	client, err := salable.NewSalable(apiKey, opts...)
	return client, probe, err
}

type headerProbe struct {
	next     http.RoundTripper
	strip    bool
	versions []string
}

func (p *headerProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	if p.strip {
		req.Header.Del("version")
	}
	p.versions = append(p.versions, req.Header.Get("version"))
	next := p.next
	if next == nil {
		next = http.DefaultTransport
	}
	return next.RoundTrip(req)
}

func loadAPIKey() string {
	if value := strings.TrimSpace(os.Getenv("SALABLE_API_KEY")); value != "" {
		return value
	}
	file, err := os.Open(".env")
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "SALABLE_API_KEY" {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}

func unique(values []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
