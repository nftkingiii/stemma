package fingerprint

import (
	"os"
	"regexp"
	"testing"
)

// The Go build must be the Gno source, byte for byte.
func TestSameSourceAsGno(t *testing.T) {
	gno, err := os.ReadFile("../../gno/p/fingerprint/fingerprint.gno")
	if err != nil {
		t.Fatal(err)
	}
	goSrc, err := os.ReadFile("fingerprint.go")
	if err != nil {
		t.Fatal(err)
	}
	if string(gno) != string(goSrc) {
		t.Fatal("internal/fingerprint/fingerprint.go differs from gno/p/fingerprint/fingerprint.gno; run scripts/sync-fingerprint.sh")
	}
}

// The Go build must reproduce the golden fingerprint the Gno test pins.
func TestGoldenMatchesGno(t *testing.T) {
	src, err := os.ReadFile("../../gno/p/fingerprint/golden_test.gno")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`"(sf1:[0-9a-f]{64})"`).FindSubmatch(src)
	if m == nil {
		t.Fatal("golden not found")
	}
	parentPath := "gno.land/r/alice/dice"
	files := []File{
		{Name: "dice.gno", Body: "package dice\n\nimport \"" + parentPath + "/util\"\n\nconst Edge = 2\n"},
		{Name: "gnomod.toml", Body: "module = \"" + parentPath + "\"\n"},
		{Name: "dice_test.gno", Body: "package dice\n"},
	}
	if got := Fingerprint(files, parentPath); got != string(m[1]) {
		t.Fatalf("Go %s != Gno %s", got, m[1])
	}
}
