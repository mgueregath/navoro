package dbexplorer

import (
	"embed"
	"encoding/json"
	"io/fs"
	"regexp"
)

//go:embed all:frontend/dist
var distFS embed.FS

// AssetsFS returns the built frontend (frontend/dist) as an fs.FS rooted at
// the dist directory, for serving via http.FileServer.
func AssetsFS() (fs.FS, error) {
	return fs.Sub(distFS, "frontend/dist")
}

var configScriptRe = regexp.MustCompile(`(?s)(<script id="navoro-config"[^>]*>).*?(</script>)`)

type embeddedConfig struct {
	Session string `json:"session"`
	DbType  string `json:"dbType"`
	Port    string `json:"port"`
	Path    string `json:"path"`
	ApiBase string `json:"apiBase"`
}

// RenderIndexHTML reads the built index.html and injects session/dbType/
// port/path/apiBase into its #navoro-config script tag, replacing the
// previous PLACEHOLDER_* string-substitution mechanism now that the frontend
// is a Vite build (hashed asset filenames can't be substituted directly).
// Standalone mode calls this with all-empty strings, leaving `{}` in place.
func RenderIndexHTML(sessionID, dbType, portStr, remotePath, apiBase string) ([]byte, error) {
	assets, err := AssetsFS()
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	cfg, err := json.Marshal(embeddedConfig{
		Session: sessionID,
		DbType:  dbType,
		Port:    portStr,
		Path:    remotePath,
		ApiBase: apiBase,
	})
	if err != nil {
		return nil, err
	}

	loc := configScriptRe.FindSubmatchIndex(index)
	if loc == nil {
		// No marker found (shouldn't happen with our own index.html) — serve
		// the page unmodified rather than failing the request.
		return index, nil
	}
	// loc: [fullStart, fullEnd, g1Start, g1End, g2Start, g2End]
	var out []byte
	out = append(out, index[:loc[3]]...) // everything through the end of the opening <script> tag
	out = append(out, cfg...)
	out = append(out, index[loc[4]:]...) // from the start of </script> onward
	return out, nil
}
