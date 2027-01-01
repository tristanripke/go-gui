//go:build !js && !darwin && !android

package gl

import (
	"net/url"
	"path/filepath"
	"strings"
)

// formatURIList encodes local filesystem paths as an RFC 2483
// text/uri-list payload separated by CRLF for Xdnd and Wayland
// drag-and-drop targets.
func formatURIList(paths []string) string {
	var sb strings.Builder
	for _, p := range paths {
		if p == "" {
			continue
		}
		slashPath := filepath.ToSlash(p)
		if !strings.HasPrefix(slashPath, "/") {
			slashPath = "/" + slashPath
		}
		u := url.URL{Scheme: "file", Path: slashPath}
		sb.WriteString(u.String())
		sb.WriteString("\r\n")
	}
	return sb.String()
}
