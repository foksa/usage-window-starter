// summarize turns measure.sh's JSON lines into the Markdown tables in
// docs/research/electrobun-ui-panel.md:
//
//	go run ./summarize results/launch.jsonl results/idle.jsonl
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

type record struct {
	Mode            string  `json:"mode"`
	Case            string  `json:"case"`
	ScriptMs        float64 `json:"scriptMs"`
	AttachMs        float64 `json:"attachMs"`
	PaintMs         float64 `json:"paintMs"`
	HelpersBefore   int     `json:"helpersBefore"`
	OpenAppKiB      float64 `json:"openAppKiB"`
	OpenHelperKiB   float64 `json:"openHelperKiB"`
	ClosedAppKiB    float64 `json:"closedAppKiB"`
	ClosedHelperKiB float64 `json:"closedHelperKiB"`
	Error           string  `json:"error"`
}

func main() {
	for _, path := range os.Args[1:] {
		if err := summarize(path); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func summarize(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	groups := map[string][]record{}
	var order []string
	errors := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r record
		if json.Unmarshal(sc.Bytes(), &r) != nil || r.Case == "" {
			continue
		}
		if r.Error != "" || r.PaintMs == 0 {
			errors++
			continue
		}
		k := r.Mode + " / " + r.Case
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	sort.Strings(order)
	fmt.Printf("### %s (%d failed opens left out)\n\n", path, errors)
	fmt.Println("| variant / case | N | paint median | paint p90 | min | max | script or attach median |")
	fmt.Println("|---|---|---|---|---|---|---|")
	for _, k := range order {
		rs := groups[k]
		paint := pick(rs, func(r record) float64 { return r.PaintMs })
		stage := pick(rs, func(r record) float64 { return r.ScriptMs + r.AttachMs })
		fmt.Printf("| %s | %d | %.0f ms | %.0f ms | %.0f | %.0f | %.0f ms |\n", k, len(rs), median(paint), p90(paint), paint[0], paint[len(paint)-1], median(stage))
	}
	fmt.Println()
	fmt.Println("| variant / case | app open | helpers open | total open | app closed | helpers closed | total closed |")
	fmt.Println("|---|---|---|---|---|---|---|")
	for _, k := range order {
		rs := groups[k]
		m := func(get func(r record) float64) float64 { return median(pick(rs, get)) / 1024 }
		ao, ho := m(func(r record) float64 { return r.OpenAppKiB }), m(func(r record) float64 { return r.OpenHelperKiB })
		ac, hc := m(func(r record) float64 { return r.ClosedAppKiB }), m(func(r record) float64 { return r.ClosedHelperKiB })
		to := m(func(r record) float64 { return r.OpenAppKiB + r.OpenHelperKiB })
		tc := m(func(r record) float64 { return r.ClosedAppKiB + r.ClosedHelperKiB })
		fmt.Printf("| %s | %.0f MB | %.0f MB | %.0f MB | %.0f MB | %.0f MB | %.0f MB |\n", k, ao, ho, to, ac, hc, tc)
	}
	fmt.Println()
	fmt.Println("Raw paint times (ms, in run order):")
	fmt.Println()
	for _, k := range order {
		var vals []string
		for _, r := range groups[k] {
			vals = append(vals, fmt.Sprintf("%.0f", r.PaintMs))
		}
		fmt.Printf("- %s: %s\n", k, strings.Join(vals, ", "))
	}
	fmt.Println()
	return sc.Err()
}

func pick(rs []record, get func(record) float64) []float64 {
	v := make([]float64, len(rs))
	for i, r := range rs {
		v[i] = get(r)
	}
	sort.Float64s(v)
	return v
}

func median(v []float64) float64 {
	n := len(v)
	if n == 0 {
		return math.NaN()
	}
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// p90 by nearest rank.
func p90(v []float64) float64 {
	if len(v) == 0 {
		return math.NaN()
	}
	return v[int(math.Ceil(0.9*float64(len(v))))-1]
}
