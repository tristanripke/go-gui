//go:build linux

package gl

import (
	"net/url"
	"strings"
)

// parseURIList decodes an RFC 2483 text/uri-list payload into local file
// paths. Trailing NUL padding bytes (common in X11 properties) are stripped,
// while URIs containing embedded NUL bytes (raw or %00) are rejected.
// Comments (lines starting with '#'), blank lines, non-file URIs, and
// remote-host file:// URIs are skipped. Percent-encoded bytes (e.g. %20 for
// spaces or UTF-8 sequences) are unescaped.
func parseURIList(raw string) []string {
	raw = strings.TrimRight(raw, "\x00")
	var paths []string
	for len(raw) > 0 {
		var line string
		if idx := strings.IndexByte(raw, '\n'); idx >= 0 {
			line, raw = raw[:idx], raw[idx+1:]
		} else {
			line, raw = raw, ""
		}
		line = strings.TrimSuffix(line, "\r")
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if p, ok := decodeLocalFileURI(line); ok {
			paths = append(paths, p)
		}
	}
	return paths
}

// decodeLocalFileURI converts a local file:// URI into a filesystem path.
// Accepts file:///path and file://localhost/path (case-insensitive scheme
// and localhost). Rejects remote hosts, malformed percent escapes, and
// embedded NUL bytes.
func decodeLocalFileURI(raw string) (string, bool) {
	if strings.IndexByte(raw, 0) >= 0 {
		return "", false
	}
	if len(raw) < len("file://") || !strings.EqualFold(raw[:len("file://")], "file://") {
		return "", false
	}
	rest := raw[len("file://"):]
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return "", false
	}
	host := rest[:slash]
	if host != "" && !strings.EqualFold(host, "localhost") {
		return "", false
	}
	escapedPath := rest[slash:]
	// Strip optional query or fragment if a sender included one.
	if q := strings.IndexAny(escapedPath, "?#"); q >= 0 {
		escapedPath = escapedPath[:q]
	}
	decoded, err := url.PathUnescape(escapedPath)
	if err != nil || decoded == "" || strings.IndexByte(decoded, 0) >= 0 {
		return "", false
	}
	return decoded, true
}
