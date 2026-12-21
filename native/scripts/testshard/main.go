// Command testshard runs the tests of internal/app, which take most of the
// suite's time one after another, in shards: one of them, as each job of the
// Test workflow does,
//
//	go run ./scripts/testshard -n 8 -i 2
//
// or all of them at once, each in a process of its own:
//
//	go run ./scripts/testshard -n 8
//
// Every test is in exactly one shard. weights.txt holds the seconds of the
// slow ones, which only balance the shards: a test missing from it, or out
// of date in it, still runs. -times says what the tests took, to update it.
package main

import (
	"bufio"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pkg = "./internal/app"

//go:embed weights.txt
var weightsText string

func main() {
	n := flag.Int("n", 8, "how many shards")
	index := flag.Int("i", 0, "the shard to run, from 1; 0 runs them all at once")
	timeout := flag.Duration("timeout", 20*time.Minute, "the time a shard may take")
	times := flag.Bool("times", false, "print the tests that took a second or more, as weights.txt holds them")
	dry := flag.Bool("list", false, "print the tests of the shards and run nothing")
	flag.Parse()
	if *n < 1 || *index < 0 || *index > *n {
		fail(fmt.Errorf("no shard %d of %d", *index, *n))
	}
	ok, err := run(*n, *index, *timeout, *times, *dry)
	if err != nil {
		fail(err)
	}
	if !ok {
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "testshard:", err)
	os.Exit(1)
}

// run builds the tests and runs shard index of n, or all of them at 0,
// saying whether they passed.
func run(n, index int, timeout time.Duration, times, dry bool) (bool, error) {
	dir, err := os.MkdirTemp("", "testshard")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "app.test")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "test", "-c", "-o", binary, pkg)
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return false, fmt.Errorf("building the tests: %w", err)
	}
	list := exec.Command(binary, "-test.list", ".*")
	list.Dir, list.Stderr = pkg, os.Stderr
	out, err := list.Output()
	if err != nil {
		return false, fmt.Errorf("listing the tests: %w", err)
	}
	var tests []string
	for _, line := range strings.Fields(string(out)) {
		// Benchmarks don't run without -test.bench. Fuzz tests and examples
		// run as tests do.
		for _, kind := range []string{"Test", "Fuzz", "Example"} {
			if strings.HasPrefix(line, kind) {
				tests = append(tests, line)
			}
		}
	}
	if len(tests) == 0 {
		return false, fmt.Errorf("no tests in %s", pkg)
	}
	weights, err := parseWeights(weightsText)
	if err != nil {
		return false, err
	}
	shards := split(tests, weights, n)

	var group sync.WaitGroup
	var lock sync.Mutex // guards the output and passed
	passed := true
	for i, shard := range shards {
		if index != 0 && index != i+1 {
			continue
		}
		if dry {
			fmt.Printf("shard %d: %s\n", i+1, strings.Join(shard, " "))
			continue
		}
		if len(shard) == 0 {
			continue
		}
		group.Go(func() {
			start := time.Now()
			cmd := exec.Command(binary, "-test.v", "-test.timeout", timeout.String(),
				"-test.run", "^("+strings.Join(shard, "|")+")$")
			cmd.Dir = pkg
			out, err := cmd.CombinedOutput()
			lock.Lock()
			defer lock.Unlock()
			report(string(out), err != nil, times)
			result := "ok"
			if err != nil {
				result, passed = "FAIL", false
			}
			fmt.Printf("%s\tshard %d of %d\t%d tests\t%.0fs\n", result, i+1, n, len(shard), time.Since(start).Seconds())
		})
	}
	group.Wait()
	return passed, nil
}

// split deals the tests out to n shards, the slow ones first, each to the
// shard that has the least to do. The order is only of the names and the
// weights, so that the jobs of one commit agree; within a shard the tests
// run in the package's order.
func split(tests []string, weights map[string]float64, n int) [][]string {
	const usual = 0.1
	weight := func(test string) float64 {
		if w, ok := weights[test]; ok {
			return w
		}
		return usual
	}
	order := slices.Clone(tests)
	slices.SortStableFunc(order, func(a, b string) int {
		if d := weight(b) - weight(a); d > 0 {
			return 1
		} else if d < 0 {
			return -1
		}
		return strings.Compare(a, b)
	})
	shards, loads := make([][]string, n), make([]float64, n)
	for _, test := range order {
		least := 0
		for i := range loads {
			if loads[i] < loads[least] {
				least = i
			}
		}
		shards[least] = append(shards[least], test)
		loads[least] += weight(test)
	}
	place := make(map[string]int, len(tests))
	for i, test := range tests {
		place[test] = i
	}
	for _, shard := range shards {
		slices.SortFunc(shard, func(a, b string) int { return place[a] - place[b] })
	}
	return shards
}

// parseWeights reads lines of a test's name and its seconds.
func parseWeights(text string) (map[string]float64, error) {
	weights := map[string]float64{}
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(line, "#") {
			continue
		}
		if len(fields) != 2 {
			return nil, fmt.Errorf("weights.txt: %q", strings.TrimSpace(line))
		}
		seconds, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return nil, fmt.Errorf("weights.txt: %w", err)
		}
		weights[fields[0]] = seconds
	}
	return weights, nil
}

var tookLine = regexp.MustCompile(`^--- (?:PASS|FAIL): (\S+) \(([0-9.]+)s\)`)

// report prints all a failed shard said, nothing of one that passed, and
// the slow tests of either when times.
func report(out string, failed, times bool) {
	if failed {
		fmt.Print(out)
	}
	if !times {
		return
	}
	scan := bufio.NewScanner(strings.NewReader(out))
	scan.Buffer(nil, 1<<20)
	for scan.Scan() {
		m := tookLine.FindStringSubmatch(scan.Text())
		if m == nil {
			continue
		}
		if seconds, _ := strconv.ParseFloat(m[2], 64); seconds >= 1 {
			fmt.Printf("%s %.1f\n", m[1], seconds)
		}
	}
}
