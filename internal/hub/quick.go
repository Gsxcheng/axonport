package hub

import (
	"context"
	"regexp"
	"strings"

	"hub.local/internal/market"
	"hub.local/internal/plugin"
)

var (
	packageRe = regexp.MustCompile(`^(@[a-z0-9~][a-z0-9._~-]*/)?[a-z0-9~][a-z0-9._~-]*(@[0-9A-Za-z.+-]+)?$`)
	repoRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)
)

// PrepareQuick takes whatever somebody has at hand: the name of an npm package,
// a repository, or a command.
func (h *Hub) PrepareQuick(ctx context.Context, text string) (*Preview, error) {
	text = strings.TrimSpace(text)
	bare := strings.TrimPrefix(strings.TrimPrefix(text, "https://"), "www.")
	if !strings.ContainsAny(text, " \n") && (repoRe.MatchString(text) || strings.HasPrefix(bare, "github.com/") || strings.HasPrefix(bare, "gitlab.com/")) {
		return h.PrepareGit(ctx, text)
	}
	if !packageRe.MatchString(text) {
		return h.PrepareText(text, "", "")
	}
	if strings.LastIndex(text, "@") <= 0 { // the version of today, so that it stays the same
		v, err := market.Latest(ctx, text)
		if err != nil {
			return nil, err
		}
		if v == "" {
			return nil, plugin.NewProblem("npm 上没有「"+text+"」。Python 的包请写成 uvx 加名字。", "npm has no “"+text+"”. For a Python package, write uvx and its name.")
		}
		text += "@" + v
	}
	return h.PrepareText("npx -y "+text, "", "")
}
