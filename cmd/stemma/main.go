// Command stemma fingerprints gno.land packages, diffs a realm against the
// one it came from, and scans a whole chain for copies and forks.
//
//	stemma fp <pkgpath>
//	stemma diff [-json] <child> <parent>
//	stemma scan [-out dir] [-min 0.6]
//	stemma observe <child> <parent> -key <gnokey name>   (prints the gnokey command)
//
// All commands are reads. observe prints a gnokey command for you to run;
// it never touches a key.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nftkingiii/stemma/internal/chain"
	"github.com/nftkingiii/stemma/internal/compare"
	"github.com/nftkingiii/stemma/internal/fingerprint"
)

// LineageRealm is where the lineage realm is deployed; override with
// -realm or STEMMA_REALM.
var LineageRealm = envOr("STEMMA_REALM", "gno.land/r/stemma/lineage")

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	network := fs.String("net", envOr("STEMMA_NET", "onyx"), "network: onyx or mainnet")
	cache := fs.String("cache", envOr("STEMMA_CACHE", filepath.Join(os.TempDir(), "stemma-cache")), "source cache directory")
	asJSON := fs.Bool("json", false, "print JSON")
	out := fs.String("out", "scan", "scan output directory")
	minSim := fs.Float64("min", 0.6, "scan: minimum line overlap (Jaccard) to consider a pair")
	workers := fs.Int("workers", 6, "scan: parallel fetches")
	key := fs.String("key", "", "observe: gnokey key name")
	realmPath := fs.String("realm", LineageRealm, "lineage realm path")
	cmdOnly := fs.Bool("cmd-only", false, "observe: print only the gnokey command")
	_ = fs.Parse(args)
	net, ok := chain.Networks[*network]
	if !ok {
		fail("unknown network " + *network)
	}
	c := chain.New(net, *cache)
	rest := fs.Args()

	switch cmd {
	case "fp":
		need(rest, 1)
		files, err := c.Files(rest[0])
		check(err)
		fmt.Println(fingerprint.Fingerprint(files, rest[0]))
		for _, f := range files {
			mark := "  "
			if fingerprint.Counts(f.Name) {
				mark = "* "
			}
			fmt.Println(mark + f.Name)
		}
	case "diff":
		need(rest, 2)
		r := diff(c, rest[0], rest[1])
		if *asJSON {
			printJSON(r)
			return
		}
		printDiff(r)
	case "observe":
		need(rest, 2)
		r := diff(c, rest[0], rest[1])
		if !*cmdOnly {
			printDiff(r)
			fmt.Println()
			fmt.Println("# Record this observation on " + net.Name + " (you sign it with your own key):")
		}
		fmt.Println(observeCmd(net, *realmPath, *key, r))
	case "scan":
		check(scan(c, *out, *minSim, *workers))
	default:
		usage()
	}
}

func diff(c *chain.Client, child, parent string) compare.Result {
	cf, err := c.Files(child)
	check(err)
	pf, err := c.Files(parent)
	check(err)
	return compare.Compare(child, cf, parent, pf)
}

func printDiff(r compare.Result) {
	fmt.Printf("child   %s\n        %s\n", r.Child, r.ChildFP)
	fmt.Printf("parent  %s\n        %s\n\n", r.Parent, r.ParentFP)
	if r.ChildFP == r.ParentFP {
		fmt.Println("COPY: identical source under another path.")
		return
	}
	fmt.Printf("FORK: %d.%d%% of the parent kept, +%d -%d lines\n", r.SimilarityBP/100, (r.SimilarityBP%100)/10, r.Added, r.Removed)
	if len(r.Notable) > 0 {
		fmt.Println("\nNotable:")
		for _, n := range r.Notable {
			fmt.Println("  - " + n)
		}
	}
	for _, f := range r.Files {
		fmt.Printf("\n--- %s\n", f.Name)
		printHunks(f.Ops)
	}
}

// printHunks prints changed lines with two lines of context.
func printHunks(ops []compare.Op) {
	show := make([]bool, len(ops))
	for i, o := range ops {
		if o.Kind != ' ' {
			for k := i - 2; k <= i+2; k++ {
				if k >= 0 && k < len(ops) {
					show[k] = true
				}
			}
		}
	}
	gap := false
	for i, o := range ops {
		if !show[i] {
			gap = true
			continue
		}
		if gap {
			fmt.Println("  ...")
			gap = false
		}
		fmt.Printf("%c %4d  %s\n", o.Kind, o.Line, o.Text)
	}
}

func observeCmd(net chain.Network, realm, key string, r compare.Result) string {
	if key == "" {
		key = "<your-key>"
	}
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	return strings.Join([]string{
		"gnokey maketx call",
		"  -pkgpath " + realm,
		"  -func Observe",
		"  -args " + q(r.Child),
		"  -args " + q(r.Parent),
		"  -args " + r.ChildFP,
		"  -args " + r.ParentFP,
		"  -args " + strconv.Itoa(r.SimilarityBP),
		"  -args " + strconv.Itoa(r.Added),
		"  -args " + strconv.Itoa(r.Removed),
		"  -args " + q(strings.Join(r.Notable, "|")),
		"  -gas-fee 50000ugnot -gas-wanted 30000000 -max-deposit 5000000ugnot",
		"  -chainid " + net.ChainID + " -remote " + net.RPC + ":443",
		"  -broadcast " + key,
	}, " \\\n")
}

func printJSON(v any) {
	e := json.NewEncoder(os.Stdout)
	e.SetIndent("", "  ")
	check(e.Encode(v))
}

func need(a []string, n int) {
	if len(a) < n {
		usage()
	}
}

func envOr(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func check(err error) {
	if err != nil {
		fail(err.Error())
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, "stemma: "+msg)
	os.Exit(1)
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage:
  stemma fp <pkgpath>
  stemma diff [-json] <child> <parent>
  stemma observe [-key name] <child> <parent>
  stemma scan [-out dir] [-min 0.6]
flags: -net onyx|mainnet  -cache dir  -realm gno.land/r/.../lineage`)
	os.Exit(2)
}
