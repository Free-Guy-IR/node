package speedcap

import (
	"os"
	"strings"
	"testing"
)

func storeCopyInThePatch(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../patches/xray-per-user-speed-cap.patch")
	if err != nil {
		t.Fatal(err)
	}
	const header = "diff --git a/testing/speedcapnode/store.go b/testing/speedcapnode/store.go\n"
	start := strings.Index(string(raw), header)
	if start < 0 {
		t.Fatal("the xray patch carries no copy of the node store for its differential test")
	}
	section := string(raw)[start+len(header):]
	if next := strings.Index(section, "\ndiff --git "); next >= 0 {
		section = section[:next+1]
	}
	hunk := strings.Index(section, "\n@@ ")
	if hunk < 0 {
		t.Fatal("the store copy in the xray patch has no hunk")
	}
	body := section[hunk+1:]
	body = body[strings.Index(body, "\n")+1:]
	var copied strings.Builder
	for _, line := range strings.SplitAfter(body, "\n") {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "+") {
			t.Fatalf("the store copy in the xray patch is not a new file: %q", line)
		}
		copied.WriteString(line[1:])
	}
	return copied.String()
}

func TestTheXrayPatchTestsThisExactStore(t *testing.T) {
	store, err := os.ReadFile("store.go")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(string(store), "package speedcap\n", "package speedcapnode\n", 1)
	if got := storeCopyInThePatch(t); got != want {
		t.Fatal("testing/speedcapnode/store.go in patches/xray-per-user-speed-cap.patch differs from pkg/speedcap/store.go; copy the store into the patch so its differential test runs against this code")
	}
}
