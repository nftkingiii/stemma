package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nftkingiii/stemma/internal/chain"
	"github.com/nftkingiii/stemma/internal/compare"
	"github.com/nftkingiii/stemma/internal/fingerprint"
)

type pkgInfo struct {
	Path    string
	FP      string
	Height  int64
	Creator string
	Lines   map[string]bool // significant normalized lines
	files   []fingerprint.File
}

// Edge is one inferred parent -> child relation.
type Edge struct {
	Kind          string   `json:"kind"` // copy or fork
	Child         string   `json:"child"`
	Parent        string   `json:"parent"`
	ChildHeight   int64    `json:"child_height"`
	ParentHeight  int64    `json:"parent_height"`
	ChildCreator  string   `json:"child_creator"`
	ParentCreator string   `json:"parent_creator"`
	SameCreator   bool     `json:"same_creator"`
	Overlap       float64  `json:"overlap"`
	ChildFP       string   `json:"child_fp"`
	ParentFP      string   `json:"parent_fp"`
	SimilarityBP  int      `json:"similarity_bp"`
	Added         int      `json:"added"`
	Removed       int      `json:"removed"`
	Notable       []string `json:"notable"`
}

// ScanResult is written to <out>/scan.json.
type ScanResult struct {
	Network    string    `json:"network"`
	ScannedAt  time.Time `json:"scanned_at"`
	Packages   int       `json:"packages"`
	Fetched    int       `json:"fetched"`
	Failed     []string  `json:"failed"`
	CopyGroups int       `json:"copy_groups"`
	Edges      []Edge    `json:"edges"`
}

func scan(c *chain.Client, out string, minSim float64, workers int) error {
	var paths []string
	for _, prefix := range []string{"gno.land/r/", "gno.land/p/"} {
		p, err := c.Paths(prefix)
		if err != nil {
			return err
		}
		paths = append(paths, p...)
	}
	deploys, err := c.Deploys()
	if err != nil {
		return fmt.Errorf("indexer: %w", err)
	}
	fmt.Fprintf(os.Stderr, "%d packages, %d deploys indexed\n", len(paths), len(deploys))

	pkgs := make([]*pkgInfo, len(paths))
	var failed []string
	var mu sync.Mutex
	var wg sync.WaitGroup
	jobs := make(chan int)
	done := 0
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				p := paths[i]
				files, err := c.Files(p)
				mu.Lock()
				done++
				if done%100 == 0 {
					fmt.Fprintf(os.Stderr, "fetched %d/%d\n", done, len(paths))
				}
				if err != nil {
					failed = append(failed, p+": "+err.Error())
					mu.Unlock()
					continue
				}
				mu.Unlock()
				d := deploys[p]
				pi := &pkgInfo{Path: p, FP: fingerprint.Fingerprint(files, p), Height: d.Height, Creator: d.Creator, Lines: map[string]bool{}, files: files}
				for _, ls := range compare.Lines(files, p) {
					for _, l := range ls {
						if t := strings.TrimSpace(l); len(t) >= 12 {
							pi.Lines[t] = true
						}
					}
				}
				pkgs[i] = pi
			}
		}()
	}
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	var all []*pkgInfo
	for _, p := range pkgs {
		if p != nil {
			all = append(all, p)
		}
	}
	res := ScanResult{Network: c.Net.Name, ScannedAt: time.Now().UTC(), Packages: len(paths), Fetched: len(all), Failed: failed}

	// Copies: identical fingerprints. The earliest deploy is the original.
	byFP := map[string][]*pkgInfo{}
	for _, p := range all {
		byFP[p.FP] = append(byFP[p.FP], p)
	}
	isCopy := map[string]bool{}
	for _, g := range byFP {
		if len(g) < 2 {
			continue
		}
		res.CopyGroups++
		sort.Slice(g, func(i, j int) bool { return older(g[i], g[j]) })
		for _, ch := range g[1:] {
			if !strings.HasPrefix(ch.Path, "gno.land/r/") {
				continue
			}
			isCopy[ch.Path] = true
			res.Edges = append(res.Edges, edge("copy", ch, g[0], 1, compare.Compare(ch.Path, ch.files, g[0].Path, g[0].files)))
		}
	}

	// Forks: high line overlap with an older package. Lines that appear in
	// many packages (boilerplate) do not count as evidence.
	df := map[string]int{}
	for _, p := range all {
		for l := range p.Lines {
			df[l]++
		}
	}
	index := map[string][]*pkgInfo{}
	for _, p := range all {
		for l := range p.Lines {
			if df[l] <= 40 {
				index[l] = append(index[l], p)
			}
		}
	}
	for _, ch := range all {
		if !strings.HasPrefix(ch.Path, "gno.land/r/") || isCopy[ch.Path] {
			continue
		}
		sig := 0
		shared := map[*pkgInfo]int{}
		for l := range ch.Lines {
			if df[l] > 40 {
				continue
			}
			sig++
			for _, o := range index[l] {
				if o != ch {
					shared[o]++
				}
			}
		}
		if sig < 8 {
			continue
		}
		var best *pkgInfo
		bestJ := 0.0
		for o, s := range shared {
			if o.FP == ch.FP || !older(o, ch) || isDescendantPath(o.Path, ch.Path) {
				continue
			}
			osig := 0
			for l := range o.Lines {
				if df[l] <= 40 {
					osig++
				}
			}
			j := float64(s) / float64(sig+osig-s)
			if j > bestJ {
				best, bestJ = o, j
			}
		}
		if best == nil || bestJ < minSim {
			continue
		}
		res.Edges = append(res.Edges, edge("fork", ch, best, bestJ, compare.Compare(ch.Path, ch.files, best.Path, best.files)))
	}

	sort.Slice(res.Edges, func(i, j int) bool {
		a, b := res.Edges[i], res.Edges[j]
		if a.SameCreator != b.SameCreator {
			return !a.SameCreator
		}
		if (len(a.Notable) > 0) != (len(b.Notable) > 0) {
			return len(a.Notable) > 0
		}
		return a.Child < b.Child
	})

	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	if err := os.WriteFile(filepath.Join(out, "scan.json"), b, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "report.md"), []byte(report(res)), 0o644); err != nil {
		return err
	}
	cross := 0
	for _, e := range res.Edges {
		if !e.SameCreator {
			cross++
		}
	}
	fmt.Fprintf(os.Stderr, "%d edges (%d across different creators), %d copy groups, %d fetch failures -> %s\n",
		len(res.Edges), cross, res.CopyGroups, len(failed), out)
	return nil
}

func edge(kind string, ch, par *pkgInfo, overlap float64, r compare.Result) Edge {
	return Edge{
		Kind: kind, Child: ch.Path, Parent: par.Path,
		ChildHeight: ch.Height, ParentHeight: par.Height,
		ChildCreator: ch.Creator, ParentCreator: par.Creator,
		SameCreator: ch.Creator != "" && ch.Creator == par.Creator,
		Overlap:     overlap,
		ChildFP:     r.ChildFP, ParentFP: r.ParentFP,
		SimilarityBP: r.SimilarityBP, Added: r.Added, Removed: r.Removed,
		Notable: r.Notable,
	}
}

// older orders by deploy height, then path, so ties are deterministic.
func older(a, b *pkgInfo) bool {
	if a.Height != b.Height {
		return a.Height < b.Height
	}
	return a.Path < b.Path
}

// A package inside the child's own tree (r/x/app/util for r/x/app) is a
// part, not a parent.
func isDescendantPath(p, child string) bool {
	return strings.HasPrefix(p, child+"/") || strings.HasPrefix(child, p+"/")
}

func report(r ScanResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Stemma scan of %s\n\n", r.Network)
	fmt.Fprintf(&b, "Scanned %s. %d packages listed, %d fetched, %d failed. %d groups of identical source.\n\n",
		r.ScannedAt.Format(time.RFC3339), r.Packages, r.Fetched, len(r.Failed), r.CopyGroups)
	b.WriteString("Parent = the older deploy with the highest line overlap. Inferred, not declared: check with `stemma diff <child> <parent>`.\n\n")
	b.WriteString("| kind | child | parent | same creator | kept | +/- | first notable change |\n|---|---|---|---|---|---|---|\n")
	for _, e := range r.Edges {
		n := ""
		if len(e.Notable) > 0 {
			n = e.Notable[0]
		}
		same := "no"
		if e.SameCreator {
			same = "yes"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %d.%d%% | +%d -%d | %s |\n", e.Kind,
			strings.TrimPrefix(e.Child, "gno.land"), strings.TrimPrefix(e.Parent, "gno.land"), same,
			e.SimilarityBP/100, (e.SimilarityBP%100)/10, e.Added, e.Removed, n)
	}
	return b.String()
}
