//go:build linux

package gl

import (
	"slices"
	"testing"
)

func TestParseURIList(t *testing.T) {
	raw := "# comment line\r\n" +
		"\r\n" +
		"file:///var/data/My%20Notes/doc%231.md\r\n" +
		"file://localhost/tmp/caf%C3%A9.txt\n" +
		"file://remotehost/share/secret.txt\r\n" +
		"https://example.com/ignored.png\r\n" +
		"file:///bad%ZZescape\r\n" +
		"FILE:///var/data/file.bin?ignored=1#frag\r\n" +
		"file:///tmp/raw\x00nul.txt\r\n" +
		"file:///tmp/encoded%00nul.txt\r\n" +
		"\x00\x00"

	got := parseURIList(raw)
	want := []string{
		"/var/data/My Notes/doc#1.md",
		"/tmp/café.txt",
		"/var/data/file.bin",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("parseURIList = %#v, want %#v", got, want)
	}
}

func TestParseURIListTrailingNULs(t *testing.T) {
	got := parseURIList("file:///tmp/padded.txt\x00\x00")
	want := []string{"/tmp/padded.txt"}
	if !slices.Equal(got, want) {
		t.Fatalf("parseURIList trailing NULs = %#v, want %#v", got, want)
	}
}

func TestParseURIListEmptyAndCommentsOnly(t *testing.T) {
	if got := parseURIList(""); len(got) != 0 {
		t.Fatalf("expected empty slice, got %#v", got)
	}
	if got := parseURIList("\x00\x00"); len(got) != 0 {
		t.Fatalf("expected empty slice for NUL-only payload, got %#v", got)
	}
	if got := parseURIList("# only comment\r\n   \n"); len(got) != 0 {
		t.Fatalf("expected empty slice, got %#v", got)
	}
}
