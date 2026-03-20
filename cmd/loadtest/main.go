// loadtest drives the in-process memory-store server over real HTTP (loopback) with
// concurrent clients and reports QPS and latency percentiles.
package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/amirmohammad/findit/internal/api"
	"github.com/amirmohammad/findit/internal/catalog"
	"github.com/amirmohammad/findit/internal/search"
)

func main() {
	n := flag.Int("items", 3000, "catalog size")
	conc := flag.Int("c", 16, "concurrent clients")
	dur := flag.Duration("d", 10*time.Second, "duration")
	target := flag.String("url", "", "existing server (default: in-process memory store)")
	flag.Parse()
	base := *target
	if base == "" {
		e, st, sg := search.Demo(catalog.Generate(*n, 42))
		ts := httptest.NewServer((&api.Server{Eng: e, St: st, Sig: sg, Log: slog.New(slog.DiscardHandler)}).Router())
		defer ts.Close()
		base = ts.URL
	}
	words := []string{"red sofa", "jaket", "black laptop", "couch under 500", "wool sweater", "blender", "headphones available", "camping tent", "oak desk", "green rug", "kettle", "sneekers"}
	var mu sync.Mutex
	var lat []time.Duration
	errs := 0
	var wg sync.WaitGroup
	stop := time.Now().Add(*dur)
	cl := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *conc}}
	for i := 0; i < *conc; i++ {
		wg.Add(1)
		go func(seed uint64) {
			defer wg.Done()
			r := rand.New(rand.NewPCG(seed, 1))
			for time.Now().Before(stop) {
				// unique filter per request defeats the result cache: measures real ranking work
				u := fmt.Sprintf("%s/search?q=%s&filters=price%%3D..%d", base, url.QueryEscape(words[r.IntN(len(words))]), 100+r.IntN(5000))
				t := time.Now()
				resp, err := cl.Get(u)
				ok := err == nil && resp.StatusCode == 200
				if err == nil {
					_, _ = io.Copy(io.Discard, resp.Body)
					resp.Body.Close()
				}
				d := time.Since(t)
				mu.Lock()
				lat = append(lat, d)
				if !ok {
					errs++
				}
				mu.Unlock()
			}
		}(uint64(i))
	}
	wg.Wait()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	p := func(q float64) time.Duration { return lat[int(float64(len(lat)-1)*q)] }
	fmt.Fprintf(os.Stdout, "requests=%d errors=%d clients=%d duration=%s qps=%.0f p50=%s p95=%s p99=%s\n",
		len(lat), errs, *conc, *dur, float64(len(lat))/dur.Seconds(), p(.5), p(.95), p(.99))
}
