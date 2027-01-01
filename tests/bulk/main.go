// Command bulk runs the cases made by generate.py against our own reading code
// (internal/adapters/llm), the same code the service uses. See README.md.
//
// Without -live it asks no model: it checks that every file is accepted or
// refused as it should be, and that ids are found by pattern.
package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"goldenhour/internal/adapters/llm"
	"goldenhour/internal/config"
)

type testCase struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Tags   []string `json:"tags"`
	Text   string   `json:"text"`
	File   string   `json:"file"`
	Expect expect   `json:"expect"`
}

// result is one line of the result file. It holds no message text.
type result struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	Tags    []string `json:"tags"`
	Faults  []string `json:"faults"`
	Seconds float64  `json:"seconds"`
	CostUSD float64  `json:"cost_usd"`
}

func main() {
	home, _ := os.UserHomeDir()
	folder := flag.String("cases", filepath.Join(home, "golden-hour-data", "cases"), "folder made by generate.py")
	live := flag.Bool("live", false, "ask the real models; this costs money")
	sample := flag.Int("sample", 100, "with -live: how many cases, spread over all kinds; 0 means all")
	kind := flag.String("kind", "", "only this kind, such as image_pdf")
	tag := flag.String("tag", "", "only cases with this tag, such as very_faint")
	parallel := flag.Int("parallel", 6, "with -live: requests at the same time")
	out := flag.String("out", "", "result file; cases already in it are skipped, so a stopped run can go on")
	flag.Parse()
	if err := run(*folder, *live, *sample, *kind, *tag, *parallel, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(folder string, live bool, sample int, kind, tag string, parallel int, out string) error {
	cases, err := load(folder, kind, tag)
	if err != nil {
		return err
	}
	check := offline(folder)
	name := "offline"
	if live {
		cases = spread(cases, sample)
		if check, err = withModels(folder); err != nil {
			return err
		}
		name = "live"
	} else {
		parallel = 8
	}
	out = cmp.Or(out, filepath.Join(folder, "results-"+name+".jsonl"))
	if !live {
		_ = os.Remove(out) // an offline run is quick, so it always starts again
	}
	done, err := earlier(out)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	wanted := map[string]bool{}
	for _, c := range cases {
		wanted[c.ID] = true
	}
	todo := slices.DeleteFunc(cases, func(c testCase) bool { _, ok := done[c.ID]; return ok })
	var mu sync.Mutex
	var running sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, c := range todo {
		slots <- struct{}{}
		running.Go(func() {
			defer func() { <-slots }()
			r := check(c)
			r.ID, r.Kind, r.Tags = c.ID, c.Kind, c.Tags
			line, _ := json.Marshal(r)
			mu.Lock()
			defer mu.Unlock()
			done[c.ID] = r
			_, _ = file.Write(append(line, '\n'))
			if live && len(done)%50 == 0 {
				fmt.Printf("%d done\n", len(done))
			}
		})
	}
	running.Wait()
	maps.DeleteFunc(done, func(id string, _ result) bool { return !wanted[id] })
	report(slices.Collect(maps.Values(done)))
	fmt.Println("details:", out)
	return nil
}

func load(folder, kind, tag string) ([]testCase, error) {
	file, err := os.Open(filepath.Join(folder, "cases.jsonl"))
	if err != nil {
		return nil, fmt.Errorf("make the cases first with generate.py: %w", err)
	}
	defer file.Close()
	var cases []testCase
	for decoder := json.NewDecoder(bufio.NewReader(file)); decoder.More(); {
		var c testCase
		if err := decoder.Decode(&c); err != nil {
			return nil, err
		}
		if (kind == "" || c.Kind == kind) && (tag == "" || slices.Contains(c.Tags, tag)) {
			cases = append(cases, c)
		}
	}
	return cases, nil
}

// spread picks the same number of cases from each kind. The same size gives the same cases.
func spread(cases []testCase, size int) []testCase {
	if size <= 0 || size >= len(cases) {
		return cases
	}
	byKind := map[string][]testCase{}
	for _, c := range cases {
		byKind[c.Kind] = append(byKind[c.Kind], c)
	}
	kinds := slices.Sorted(maps.Keys(byKind))
	random := rand.New(rand.NewPCG(2027, 1))
	for _, k := range kinds {
		random.Shuffle(len(byKind[k]), func(i, j int) { byKind[k][i], byKind[k][j] = byKind[k][j], byKind[k][i] })
	}
	var picked []testCase
	for i := 0; len(picked) < size; i++ {
		for _, k := range kinds {
			if i < len(byKind[k]) && len(picked) < size {
				picked = append(picked, byKind[k][i])
			}
		}
	}
	return picked
}

func earlier(path string) (map[string]result, error) {
	done := map[string]result{}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return done, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	for decoder := json.NewDecoder(file); decoder.More(); {
		var r result
		if err := decoder.Decode(&r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		done[r.ID] = r
	}
	return done, nil
}

// offline checks what our code does before and without a model.
func offline(folder string) func(testCase) result {
	reader, _ := llm.NewReader(llm.NewClaude("no-key", "no-model", llm.Price{}))
	stopped, stop := context.WithCancel(context.Background())
	stop() // with a stopped context, no request leaves this computer
	return func(c testCase) result {
		if c.File == "" {
			return result{Faults: c.Expect.ids(llm.ReadByPattern(c.Text))}
		}
		content, err := os.ReadFile(filepath.Join(folder, c.File))
		if err != nil {
			return result{Faults: []string{"missing file"}}
		}
		_, _, err = reader.ReadFile(stopped, content)
		if refused := errors.Is(err, llm.ErrFileType); refused != (c.Expect.Readable == "refuse") {
			return result{Faults: []string{fmt.Sprintf("refused is %v", refused)}}
		}
		return result{}
	}
}

// withModels reads each case with the same models, in the same order, as cmd/server.
func withModels(folder string) (func(testCase) result, error) {
	cfg, err := config.Load(".env")
	if err != nil {
		return nil, err
	}
	var models []*llm.Model
	if cfg.MetaAPIKey != "" {
		models = append(models, llm.NewMeta(cfg.MetaAPIKey, "muse-ember-1.1", llm.Price{Input: 0.07, CacheRead: 0.002, Output: 0.35}))
	}
	if cfg.ClaudeAPIKey != "" {
		models = append(models, llm.NewClaude(cfg.ClaudeAPIKey, "claude-haiku-5-5", llm.Price{Input: 0.10, CacheRead: 0.01, Output: 0.50}))
	}
	if cfg.OpenAIAPIKey != "" {
		models = append(models, llm.NewOpenAI(cfg.OpenAIAPIKey, "gpt-6-luna", llm.Price{Input: 0.10, CacheRead: 0.01, Output: 0.50}))
	}
	reader, err := llm.NewReader(models...)
	if err != nil {
		return nil, err
	}
	return func(c testCase) result {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		began := time.Now()
		var r result
		if c.File == "" {
			claims, calls, err := reader.ReadMessage(ctx, c.Text)
			if r.Faults = []string{"no answer"}; err == nil {
				r.Faults = c.Expect.message(claims)
			}
			r.CostUSD = cost(calls)
		} else {
			content, err := os.ReadFile(filepath.Join(folder, c.File))
			if err != nil {
				return result{Faults: []string{"missing file"}}
			}
			claims, calls, err := reader.ReadFile(ctx, content)
			r.Faults, r.CostUSD = c.Expect.file(claims, err), cost(calls)
		}
		r.Seconds = time.Since(began).Seconds()
		return r
	}, nil
}

func cost(calls []llm.Call) float64 {
	var sum float64
	for _, c := range calls {
		sum += c.CostUSD
	}
	return sum
}

func report(results []result) {
	type count struct{ right, all int }
	kinds, tags, faults := map[string]count{}, map[string]count{}, map[string]int{}
	add := func(m map[string]count, key string, right bool) {
		c := m[key]
		c.all++
		if right {
			c.right++
		}
		m[key] = c
	}
	var times []float64
	var total float64
	for _, r := range results {
		right := len(r.Faults) == 0
		add(kinds, r.Kind, right)
		add(kinds, "ALL", right)
		for _, t := range r.Tags {
			add(tags, t, right)
		}
		for _, f := range r.Faults {
			name, _, _ := strings.Cut(f, ":")
			faults[name]++
		}
		times = append(times, r.Seconds)
		total += r.CostUSD
	}
	if len(results) == 0 {
		fmt.Println("no cases")
		return
	}
	fmt.Println("\nright / all, by kind")
	for _, k := range slices.Sorted(maps.Keys(kinds)) {
		fmt.Printf("  %-14s %5d / %5d\n", k, kinds[k].right, kinds[k].all)
	}
	weakest := slices.SortedFunc(maps.Keys(tags), func(a, b string) int {
		share := func(t string) float64 { return float64(tags[t].right) / float64(tags[t].all) }
		return cmp.Or(cmp.Compare(share(a), share(b)), cmp.Compare(a, b))
	})
	fmt.Println("weakest tags")
	for _, t := range weakest[:min(12, len(weakest))] {
		if tags[t].right < tags[t].all {
			fmt.Printf("  %-28s %5d / %5d\n", t, tags[t].right, tags[t].all)
		}
	}
	fmt.Println("faults")
	for _, f := range slices.SortedFunc(maps.Keys(faults), func(a, b string) int { return cmp.Or(faults[b]-faults[a], cmp.Compare(a, b)) }) {
		fmt.Printf("  %-28s %5d\n", f, faults[f])
	}
	slices.Sort(times)
	if total > 0 {
		fmt.Printf("time: median %.1f s, 95%% under %.1f s. Cost: $%.4f\n", times[len(times)/2], times[len(times)*95/100], total)
	}
}
