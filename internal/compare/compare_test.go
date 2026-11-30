package compare

import (
	"strings"
	"testing"

	"github.com/nftkingiii/stemma/internal/fingerprint"
)

const parentSrc = `package dice

import "chain/banker"

const houseEdgeBP = 200

var owner = address("g1u7y667z64x2h7vc6fmpcprgey4ck233jaww9zq")

func Roll(cur realm, guess int) int {
	return guess
}
`

func TestFeeSwapAndEdgeRaise(t *testing.T) {
	child := strings.ReplaceAll(parentSrc, "package dice", "package dice2")
	child = strings.ReplaceAll(child, "houseEdgeBP = 200", "houseEdgeBP = 900")
	child = strings.ReplaceAll(child, "g1u7y667z64x2h7vc6fmpcprgey4ck233jaww9zq", "g1zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz")
	child += "\nfunc Drain(cur realm) {\n\tbanker.NewBanker(banker.BankerTypeRealmSend, cur).SendCoins(cur.Address(), owner, nil)\n}\n"

	r := Compare("gno.land/r/bob/dice2", []fingerprint.File{{Name: "dice.gno", Body: child}},
		"gno.land/r/alice/dice", []fingerprint.File{{Name: "dice.gno", Body: parentSrc}})

	if r.ChildFP == r.ParentFP {
		t.Fatal("fingerprints must differ")
	}
	if r.Added != 6 || r.Removed != 2 {
		t.Fatalf("added %d removed %d", r.Added, r.Removed)
	}
	joined := strings.Join(r.Notable, "\n")
	for _, want := range []string{
		"dice.gno:7 address g1u7y66..w9zq to g1zzzzz..zzzz in var owner = address(\"g1zzzzz..zzzz\")",
		"number 200 to 900",
		"new exported func Drain",
		"new coin line",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, joined)
		}
	}
	if !strings.HasPrefix(r.Notable[0], "dice.gno:7 address") {
		t.Errorf("address change must come first: %v", r.Notable)
	}
	if r.SimilarityBP <= 7000 || r.SimilarityBP >= 10000 {
		t.Errorf("similarity %d", r.SimilarityBP)
	}
}

func TestRenameIsCopy(t *testing.T) {
	child := strings.ReplaceAll(parentSrc, "package dice", "package copycat")
	r := Compare("gno.land/r/bob/copycat", []fingerprint.File{{Name: "dice.gno", Body: child}},
		"gno.land/r/alice/dice", []fingerprint.File{{Name: "dice.gno", Body: parentSrc}})
	if r.ChildFP != r.ParentFP || r.Added != 0 || r.Removed != 0 || r.SimilarityBP != 10000 {
		t.Fatalf("rename must be a copy: %+v", r)
	}
}

func TestCleanMatchesRealmRules(t *testing.T) {
	if got := Clean("a`b<c>d|e\x01f é"); got != "abcdef" {
		t.Fatalf("got %q", got)
	}
}

func TestStringsAreNotCoinLines(t *testing.T) {
	if reMoney.MatchString(code(`out += "Bet with -send 100ugnot" // ugnot`)) {
		t.Fatal("text in a string or comment is not a coin movement")
	}
	if !reMoney.MatchString(code(`bk.SendCoins(a, b, chain.NewCoins(chain.NewCoin("ugnot", 1)))`)) {
		t.Fatal("a real SendCoins call is")
	}
}

func TestImportNamespaceIsNotAnAddressSwap(t *testing.T) {
	parent := `package core

import "gno.land/p/g19dzk54hhsdc3gllpksuj6gu4a3e6fl8cr6rn4w/safe"
import "gno.land/p/g19dzk54hhsdc3gllpksuj6gu4a3e6fl8cr6rn4w/types"

var admin = address("g19dzk54hhsdc3gllpksuj6gu4a3e6fl8cr6rn4w")
`
	child := strings.ReplaceAll(parent, "g19dzk54hhsdc3gllpksuj6gu4a3e6fl8cr6rn4w", "g1pq6pxhgxk2uw5shg5le6glfydpxcu74k0zh069")
	r := Compare("gno.land/r/b/core", []fingerprint.File{{Name: "admin.gno", Body: child}},
		"gno.land/r/a/core", []fingerprint.File{{Name: "admin.gno", Body: parent}})
	if len(r.Notable) != 2 {
		t.Fatalf("want one address change and one collapsed import change: %v", r.Notable)
	}
	if r.Notable[0] != "admin.gno:6 address g19dzk5..rn4w to g1pq6px..h069 in var admin = address(\"g1pq6px..h069\")" {
		t.Fatalf("admin swap must come first: %v", r.Notable)
	}
	if !strings.Contains(r.Notable[1], "import namespace g19dzk5..rn4w to g1pq6px..h069") {
		t.Fatalf("import change: %v", r.Notable)
	}
}
