package icons

import "testing"

// Package-level MustParseSVG calls panic on malformed artwork; this test
// exists so CI exercises them.
func TestIconsParse(t *testing.T) {
	if Logo == nil || Play == nil || Heart == nil || Search == nil {
		t.Fatal("expected icons to parse")
	}
}
