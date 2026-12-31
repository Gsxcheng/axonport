package bridge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// busy is a client that takes its time: something changes while each of the
// first words is on its way to it.
type busy struct {
	*httptest.ResponseRecorder
	during func(sent string)
}

func (b *busy) WriteString(s string) (int, error) {
	n, err := b.ResponseRecorder.WriteString(s)
	b.during(s)
	return n, err
}

// A change is told also when it comes while the client is being told of
// another, or that the line stands.
func TestListenMissesNoChange(t *testing.T) {
	var sig Signal
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	told := 0
	w := &busy{ResponseRecorder: httptest.NewRecorder()}
	w.during = func(s string) {
		if strings.Contains(s, "list_changed") {
			told++
		}
		if told == 2 {
			stop()
			return
		}
		sig.Fire()
	}
	r := httptest.NewRequest(http.MethodGet, "/mcp", nil).WithContext(ctx)
	r.Header.Set("Accept", "text/event-stream")
	(&Many{Changed: sig.Wait, KeepAlive: time.Hour}).ServeHTTP(w, r)
	if told != 2 {
		t.Errorf("told %d times of 2 changes", told)
	}
}
