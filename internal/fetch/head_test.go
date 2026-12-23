package fetch

import (
	"fmt"
	"strings"
	"testing"
)

func TestHead(t *testing.T) {
	a, b, c := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 64)
	line := func(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }
	list := line("# service=git-upload-pack\n") + "0000" + line(a+" HEAD\x00multi_ack symref=HEAD:refs/heads/main\n") + line(a+" refs/heads/main\n") +
		line(b+" refs/tags/v1\n") + line(c+" refs/tags/v1^{}\n") + line(b+" refs/heads/both\n") + line(a+" refs/tags/both\n") + "0000"
	for ref, want := range map[string]string{"": a, "main": a, "v1": c, "both": b, "none": ""} {
		if got, err := head(strings.NewReader(list), ref); err != nil || got != want {
			t.Errorf("%q: %q, want %q (%v)", ref, got, want, err)
		}
	}
	for _, bad := range []string{"", "<html>", "00", "ffff", "0003", "0010short"} {
		if got, err := head(strings.NewReader(bad), ""); err != nil || got != "" {
			t.Errorf("%q: %q, %v", bad, got, err)
		}
	}
}
