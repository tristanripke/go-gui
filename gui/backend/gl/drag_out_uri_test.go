//go:build !js && !darwin && !android

package gl

import "testing"

func TestFormatURIList(t *testing.T) {
	got := formatURIList([]string{"/tmp/hello world.txt", "/var/data/café #1.md"})
	want := "file:///tmp/hello%20world.txt\r\nfile:///var/data/caf%C3%A9%20%231.md\r\n"
	if got != want {
		t.Fatalf("formatURIList = %q, want %q", got, want)
	}
}
