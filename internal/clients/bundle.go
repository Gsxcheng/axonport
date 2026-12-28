package clients

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/json"
	"io"

	"hub.local/internal/brand"
)

// The Claude desktop app cannot be given an address on this computer. It opens
// a bundle, a zip with a small program inside, which it runs with its own
// Node.js and which passes everything on.

//go:embed bundle/index.js
var relay []byte

//go:embed bundle/icon.png
var icon []byte

// Bundle makes the file that the Claude desktop app installs.
func Bundle(url, token string) ([]byte, error) {
	manifest, err := json.MarshalIndent(map[string]any{
		"manifest_version": "0.3",
		"name":             brand.ID,
		"display_name":     brand.Name,
		"version":          "1.0.0",
		"description":      "Your " + brand.Name + " plugins on this computer. 这台电脑上 " + brand.Name + " 里开着的插件。",
		"author":           map[string]string{"name": brand.Name},
		"icon":             "icon.png",
		"tools_generated":  true,
		"server": map[string]any{
			"type": "node", "entry_point": "server/index.js",
			"mcp_config": map[string]any{
				"command": "node", "args": []string{"${__dirname}/server/index.js"},
				"env": map[string]string{brand.Env + "URL": url, brand.Env + "TOKEN": token},
			},
		},
		"compatibility": map[string]any{"platforms": []string{"win32", "darwin"}, "runtimes": map[string]string{"node": ">=18"}},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, f := range []struct {
		name string
		b    []byte
	}{{"manifest.json", manifest}, {"server/index.js", relay}, {"icon.png", icon}} {
		w, err := z.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.Copy(w, bytes.NewReader(f.b)); err != nil {
			return nil, err
		}
	}
	err = z.Close()
	return out.Bytes(), err
}
