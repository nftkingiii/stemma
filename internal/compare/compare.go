// Package compare diffs two packages on their normalized source, the same
// text the fingerprint hashes, and picks out the changes that matter to
// someone about to send coins: swapped addresses, changed numbers, new or
// removed coin movements, and new or removed exported functions.
package compare

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/nftkingiii/stemma/internal/fingerprint"
)

// Op is one line of a diff.
type Op struct {
	Kind byte // ' ', '-', '+'
	Text string
	Line int // line number in the parent (for ' ' and '-') or child (for '+')
}

// FileDiff is the diff of one file name.
type FileDiff struct {
	Name string
	Ops  []Op
}

// Result is a full comparison of a child package against its parent.
type Result struct {
	Child, Parent        string
	ChildFP, ParentFP    string
	ParentLines          int
	Kept, Added, Removed int
	SimilarityBP         int
	Files                []FileDiff
	Notable              []string
}

// Lines returns the normalized counted lines of a package by file name.
func Lines(files []fingerprint.File, self string) map[string][]string {
	out := map[string][]string{}
	for _, f := range files {
		if !fingerprint.Counts(f.Name) {
			continue
		}
		n := fingerprint.Normalize(f.Body, self)
		if n == "" {
			out[f.Name] = nil
			continue
		}
		out[f.Name] = strings.Split(n, "\n")
	}
	return out
}

// Compare diffs child against parent.
func Compare(child string, childFiles []fingerprint.File, parent string, parentFiles []fingerprint.File) Result {
	r := Result{
		Child: child, Parent: parent,
		ChildFP:  fingerprint.Fingerprint(childFiles, child),
		ParentFP: fingerprint.Fingerprint(parentFiles, parent),
	}
	pl := Lines(parentFiles, parent)
	cl := Lines(childFiles, child)
	names := map[string]bool{}
	for n := range pl {
		names[n] = true
	}
	for n := range cl {
		names[n] = true
	}
	sorted := make([]string, 0, len(names))
	for n := range names {
		sorted = append(sorted, n)
	}
	sort.Strings(sorted)
	for _, n := range sorted {
		ops := diffLines(pl[n], cl[n])
		r.ParentLines += len(pl[n])
		changed := false
		for _, o := range ops {
			switch o.Kind {
			case ' ':
				r.Kept++
			case '-':
				r.Removed++
				changed = true
			case '+':
				r.Added++
				changed = true
			}
		}
		if changed {
			r.Files = append(r.Files, FileDiff{Name: n, Ops: ops})
		}
	}
	if r.ParentLines > 0 {
		r.SimilarityBP = r.Kept * 10000 / r.ParentLines
	} else if r.Added == 0 {
		r.SimilarityBP = 10000
	}
	r.Notable = notable(r.Files)
	return r
}

// diffLines is a longest-common-subsequence line diff. Realm files are
// small (hundreds of lines), so the quadratic table is fine; very large
// inputs fall back to a prefix/suffix trim plus replace.
func diffLines(a, b []string) []Op {
	// Trim common prefix and suffix first.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ops := []Op{}
	for i := 0; i < pre; i++ {
		ops = append(ops, Op{' ', a[i], i + 1})
	}
	am, bm := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(am)*len(bm) > 9_000_000 {
		for i, l := range am {
			ops = append(ops, Op{'-', l, pre + i + 1})
		}
		for i, l := range bm {
			ops = append(ops, Op{'+', l, pre + i + 1})
		}
	} else {
		n, m := len(am), len(bm)
		t := make([][]int32, n+1)
		for i := range t {
			t[i] = make([]int32, m+1)
		}
		for i := n - 1; i >= 0; i-- {
			for j := m - 1; j >= 0; j-- {
				if am[i] == bm[j] {
					t[i][j] = t[i+1][j+1] + 1
				} else if t[i+1][j] >= t[i][j+1] {
					t[i][j] = t[i+1][j]
				} else {
					t[i][j] = t[i][j+1]
				}
			}
		}
		i, j := 0, 0
		for i < n || j < m {
			switch {
			case i < n && j < m && am[i] == bm[j]:
				ops = append(ops, Op{' ', am[i], pre + i + 1})
				i++
				j++
			case j < m && (i == n || t[i][j+1] > t[i+1][j]):
				ops = append(ops, Op{'+', bm[j], pre + j + 1})
				j++
			default:
				ops = append(ops, Op{'-', am[i], pre + i + 1})
				i++
			}
		}
	}
	for i := 0; i < suf; i++ {
		ops = append(ops, Op{' ', a[len(a)-suf+i], len(a) - suf + i + 1})
	}
	return ops
}

var (
	reAddr   = regexp.MustCompile(`g1[0-9a-z]{38}`)
	rePathAd = regexp.MustCompile(`/g1[0-9a-z]{38}`)
	reLineNo = regexp.MustCompile(`^([^:]*):\d+ `)
	reNum    = regexp.MustCompile(`\b\d[\d_]*\b`)
	reMoney  = regexp.MustCompile(`SendCoins|OriginSend|NewBanker|IssueCoin|RemoveCoin|\.Transfer\(|\.Mint\(|\.Burn\(|ugnot`)
	reExport = regexp.MustCompile(`^func (\([^)]*\) )?([A-Z]\w*)\(`)
	reString = regexp.MustCompile(`"(?:[^"\\]|\\.)*"` + "|`[^`]*`")
)

// code strips string literals and line comments, so words inside text a
// realm prints (such as "send ugnot") are not taken for coin movements.
func code(line string) string {
	line = reString.ReplaceAllString(line, `""`)
	if i := strings.Index(line, "//"); i >= 0 {
		line = line[:i]
	}
	return line
}

// notable extracts at most 5 short, plain-text change descriptions.
func notable(files []FileDiff) []string {
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		s = Clean(s)
		if len(s) > 120 {
			s = s[:117] + "..."
		}
		// The same change repeated on many lines of a file is one change.
		key := reLineNo.ReplaceAllString(s, "$1 ")
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, s)
	}
	for _, f := range files {
		// Pair each run of removed lines with the run of added lines after it.
		for i := 0; i < len(f.Ops); {
			if f.Ops[i].Kind == ' ' {
				i++
				continue
			}
			var del, ins []Op
			for i < len(f.Ops) && f.Ops[i].Kind == '-' {
				del = append(del, f.Ops[i])
				i++
			}
			for i < len(f.Ops) && f.Ops[i].Kind == '+' {
				ins = append(ins, f.Ops[i])
				i++
			}
			for k := 0; k < len(del) || k < len(ins); k++ {
				switch {
				case k < len(del) && k < len(ins):
					describePair(f.Name, del[k], ins[k], add)
				case k < len(ins):
					describeOne(f.Name, ins[k], "new", add)
				default:
					describeOne(f.Name, del[k], "removed", add)
				}
			}
		}
	}
	// Money and address changes first: they are the reason to look.
	sort.SliceStable(out, func(i, j int) bool { return rank(out[i]) < rank(out[j]) })
	if len(out) > 5 {
		out = out[:5]
	}
	return out
}

func rank(s string) int {
	switch {
	case strings.Contains(s, "address"):
		return 0
	case strings.Contains(s, "coin"):
		return 1
	case strings.Contains(s, "number"):
		return 2
	case strings.Contains(s, "func"):
		return 3
	case strings.Contains(s, "import namespace"):
		return 5
	}
	return 4
}

func describePair(file string, d, a Op, add func(string)) {
	da, aa := bareAddrs(d.Text), bareAddrs(a.Text)
	if len(da) > 0 && len(aa) > 0 && strings.Join(da, ",") != strings.Join(aa, ",") {
		add(fmt.Sprintf("%s:%d address %s to %s in %s", file, a.Line, short(da[0]), short(aa[0]), display(a.Text)))
		return
	}
	dp, ap := rePathAd.FindAllString(d.Text, -1), rePathAd.FindAllString(a.Text, -1)
	if len(dp) > 0 && len(ap) > 0 && strings.Join(dp, ",") != strings.Join(ap, ",") {
		add(fmt.Sprintf("%s:%d import namespace %s to %s", file, a.Line, short(dp[0][1:]), short(ap[0][1:])))
		return
	}
	// Same line apart from numbers: report the number change.
	if reNum.ReplaceAllString(d.Text, "#") == reNum.ReplaceAllString(a.Text, "#") {
		dn, an := reNum.FindAllString(d.Text, -1), reNum.FindAllString(a.Text, -1)
		for k := range dn {
			if k < len(an) && dn[k] != an[k] {
				add(fmt.Sprintf("%s:%d number %s to %s in %s", file, a.Line, dn[k], an[k], strings.TrimSpace(a.Text)))
				return
			}
		}
	}
	if reMoney.MatchString(code(a.Text)) || reMoney.MatchString(code(d.Text)) {
		add(fmt.Sprintf("%s:%d changed coin line: %s", file, a.Line, strings.TrimSpace(a.Text)))
		return
	}
	describeOne(file, a, "new", add)
}

func describeOne(file string, o Op, verb string, add func(string)) {
	t := strings.TrimSpace(o.Text)
	if m := reExport.FindStringSubmatch(t); m != nil {
		add(fmt.Sprintf("%s:%d %s exported func %s", file, o.Line, verb, m[2]))
		return
	}
	if reMoney.MatchString(code(t)) {
		add(fmt.Sprintf("%s:%d %s coin line: %s", file, o.Line, verb, t))
		return
	}
	if as := bareAddrs(t); len(as) > 0 {
		add(fmt.Sprintf("%s:%d %s address %s", file, o.Line, verb, short(as[0])))
	}
}

// bareAddrs returns addresses written as values, leaving out those that
// are only a namespace segment of a package path (".../g1abc.../pkg").
func bareAddrs(line string) []string {
	var out []string
	for _, ix := range reAddr.FindAllStringIndex(line, -1) {
		if ix[0] > 0 && line[ix[0]-1] == '/' {
			continue
		}
		out = append(out, line[ix[0]:ix[1]])
	}
	return out
}

func short(a string) string { return a[:7] + ".." + a[len(a)-4:] }

// display returns a line for a notable entry: whitespace collapsed and
// addresses shortened, so the change fits in 120 characters.
func display(line string) string {
	line = reAddr.ReplaceAllStringFunc(line, short)
	return strings.Join(strings.Fields(line), " ")
}

// Clean applies the same character rules as the lineage realm, so what the
// CLI prints is exactly what the realm will store.
func Clean(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c < 32 || c > 126 {
			continue
		}
		switch c {
		case '`', '<', '>', '|':
			continue
		}
		b.WriteRune(c)
	}
	return strings.TrimSpace(b.String())
}
