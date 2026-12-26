package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"text/tabwriter"
	"time"
)

type Service struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Addr string `json:"addr"`
}

type Result struct {
	Name    string
	Status  string
	Latency time.Duration
	Details string
}

func main() {
	configPath := flag.String("config", "services.json", "path to config file")
	timeout := flag.Duration("timeout", 2*time.Second, "check timeout")
	flag.Parse()

	data, err := os.ReadFile(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read config: %v\n", err)
		os.Exit(1)
	}

	var services []Service
	if err := json.Unmarshal(data, &services); err != nil {
		fmt.Fprintf(os.Stderr, "parse config: %v\n", err)
		os.Exit(1)
	}

	results := make([]Result, len(services))
	var wg sync.WaitGroup
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	for i, svc := range services {
		wg.Add(1)
		go func(idx int, s Service) {
			defer wg.Done()
			results[idx] = check(ctx, s, *timeout)
		}(i, svc)
	}
	wg.Wait()

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SERVICE\tSTATUS\tLATENCY\tDETAILS")
	for _, r := range results {
		color := "\033[32m"
		if r.Status != "UP" {
			color = "\033[31m"
		}
		fmt.Fprintf(w, "%s\t%s%s\033[0m\t%v\t%s\n", r.Name, color, r.Status, r.Latency.Round(time.Microsecond), r.Details)
	}
	w.Flush()
}

func check(ctx context.Context, s Service, timeout time.Duration) Result {
	start := time.Now()
	switch s.Type {
	case "tcp":
		d := net.Dialer{Timeout: timeout}
		conn, err := d.DialContext(ctx, "tcp", s.Addr)
		if err != nil {
			return Result{Name: s.Name, Status: "DOWN", Latency: time.Since(start), Details: err.Error()}
		}
		conn.Close()
	case "http":
		client := &http.Client{Timeout: timeout}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.Addr, nil)
		resp, err := client.Do(req)
		if err != nil {
			return Result{Name: s.Name, Status: "DOWN", Latency: time.Since(start), Details: err.Error()}
		}
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			return Result{Name: s.Name, Status: "DOWN", Latency: time.Since(start), Details: fmt.Sprintf("HTTP %d", resp.StatusCode)}
		}
	default:
		return Result{Name: s.Name, Status: "UNKNOWN", Details: "unsupported type"}
	}
	return Result{Name: s.Name, Status: "UP", Latency: time.Since(start)}
}