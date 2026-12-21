package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"-data", "demo", "-at", "2026-12-21T11:00", "-swing", "-paths", "50"}, &out); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"LIVE", "setups in", "Top pick:", "NIFTY 50:", "Swing setups"} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q in\n%s", want, s)
		}
	}
	for _, bad := range [][]string{{"-nope"}, {"-at", "yesterday"}, {"-data", "x"}} {
		if run(bad, &out) == nil {
			t.Fatal("expected error for", bad)
		}
	}
}
