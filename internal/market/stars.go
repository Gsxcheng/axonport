package market

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"hub.local/internal/dial"
	"hub.local/internal/plugin"
)

// starsAtOnce is how many repositories one question names. Asked one by one, the
// catalogue alone would take twenty times what GitHub allows in an hour.
const starsAtOnce = 50

// Repository gives owner/name for an address on GitHub, or nothing.
func Repository(address string) string {
	repo, _, ok := split(address)
	if !ok || !repoRe.MatchString(repo) {
		return ""
	}
	return repo
}

// Home is the repository of the server itself. For ours that is where its author
// keeps it, not our repository, which only holds how to start it. Others can
// write any address into plugin.json, so for them it is where the plugin lies.
func (l Listing) Home() string {
	if l.Repo == Ours {
		return Repository(l.Plugin.Homepage)
	}
	return l.Repo
}

// Home is the repository that an entry names, and whether it belongs to the
// account that made the entry. The registry checks who somebody is on GitHub,
// but not whose repository they write down.
func (e Entry) Home() (repo string, sure bool) {
	repo = Repository(e.Plugin.Homepage)
	account, ok := strings.CutPrefix(e.Name, "io.github.")
	account, _, _ = strings.Cut(account, "/")
	who, _, _ := strings.Cut(repo, "/")
	return repo, ok && repo != "" && strings.EqualFold(who, account)
}

// Stars asks GitHub how many stars repositories have. The answer has no entry
// for one that it does not know, and names are in lower case. What came before
// an error is given too.
func Stars(ctx context.Context, token string, repos []string) (map[string]int, error) {
	out := map[string]int{}
	if token == "" {
		return out, errors.New("GitHub only tells the stars of many repositories to those who sign in")
	}
	var ask []string
	seen := map[string]bool{}
	for _, r := range repos {
		if r = strings.ToLower(r); repoRe.MatchString(r) && !seen[r] {
			seen[r] = true
			ask = append(ask, r)
		}
	}
	var mu sync.Mutex
	var errs []error
	each((len(ask)+starsAtOnce-1)/starsAtOnce, 3, func(i int) {
		part := ask[i*starsAtOnce : min((i+1)*starsAtOnce, len(ask))]
		var got map[string]int
		var err error
		for try := range 4 {
			if got, err = starsOf(ctx, token, part); err == nil || ctx.Err() != nil {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(try+1) * pause):
			}
		}
		mu.Lock()
		defer mu.Unlock()
		for k, v := range got {
			out[k] = v
		}
		if err != nil {
			errs = append(errs, err)
		}
	})
	if len(errs) > 0 {
		return out, fmt.Errorf("stars: %d questions failed, the first: %w", len(errs), errs[0])
	}
	return out, nil
}

func starsOf(ctx context.Context, token string, repos []string) (map[string]int, error) {
	var q strings.Builder
	q.WriteString("{")
	for i, r := range repos {
		who, name, _ := strings.Cut(r, "/") // only letters, digits, dots, dashes and underscores, see repoRe
		fmt.Fprintf(&q, "r%d:repository(owner:%q,name:%q){stargazerCount} ", i, who, name)
	}
	q.WriteString("}")
	body, _ := json.Marshal(map[string]string{"query": q.String()})
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, API+"/graphql", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := dial.Client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", req.URL.Host, resp.Status)
	}
	var r struct {
		Data map[string]*struct {
			Stars int `json:"stargazerCount"`
		} `json:"data"`
		Errors []struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, err
	}
	for _, e := range r.Errors {
		if e.Type != "NOT_FOUND" { // gone or private: that one stays unknown
			return nil, errors.New("GitHub: " + line(e.Message, 200))
		}
	}
	if r.Data == nil {
		return nil, errors.New("GitHub: no answer")
	}
	out := map[string]int{}
	for i, name := range repos {
		if x := r.Data[fmt.Sprintf("r%d", i)]; x != nil {
			out[name] = x.Stars
		}
	}
	return out, nil
}

// star fills in the stars of our own plugins. Those from before stay when
// GitHub does not answer.
func (l *List) star(ctx context.Context, token string, before *List, log func(string)) {
	var repos []string
	for _, p := range l.Plugins {
		repos = append(repos, p.Home())
	}
	got, err := Stars(ctx, token, repos)
	if err != nil {
		log(err.Error())
	}
	for i := range l.Plugins {
		p := &l.Plugins[i]
		n, ok := got[strings.ToLower(p.Home())]
		if !ok && err != nil && before != nil {
			for _, x := range before.Plugins {
				if x.Key() == p.Key() && x.Home() == p.Home() {
					n = x.Stars
				}
			}
		}
		p.Stars = n
	}
}

// star does the same for the catalogue, where only repositories count that
// belong to who made the entry. Otherwise anyone could borrow the stars of
// something famous.
func (c *Catalogue) star(ctx context.Context, token string, log func(string)) {
	var repos []string
	for _, e := range c.Servers {
		if repo, sure := e.Home(); sure {
			repos = append(repos, repo)
		}
	}
	got, err := Stars(ctx, token, repos)
	if err != nil {
		log(err.Error())
	}
	known := 0
	for i := range c.Servers {
		e := &c.Servers[i]
		if repo, sure := e.Home(); sure {
			if n, ok := got[strings.ToLower(repo)]; ok {
				e.Stars = &n
				known++
			}
		}
	}
	log(fmt.Sprintf("%d of them with their stars", known))
}

// OwnStars tells the stars of the servers that our plugins start, by plugin, to
// see that GitHub still answers the way this program asks.
func OwnStars(ctx context.Context, token string, l *List) (map[string]int, error) {
	var repos []string
	for _, p := range l.Plugins {
		repos = append(repos, p.Home())
	}
	got, err := Stars(ctx, token, repos)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, p := range l.Plugins {
		if p.Home() == "" {
			continue // a service that is not on GitHub
		}
		n, ok := got[strings.ToLower(p.Home())]
		if !ok {
			return nil, plugin.NewProblem(p.Key()+"：找不到它的仓库", p.Key()+": its repository is not there")
		}
		out[p.Key()] = n
	}
	return out, nil
}
