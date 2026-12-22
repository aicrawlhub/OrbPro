package main

import (
	"regexp"
	"strings"
	"testing"
)

// An inline DOM handler (el.onkeydown = ...) that returns false cancels the
// event. The login field used `e => e.key === "Enter" && doLogin()`, which
// returns false for every other key, so users could not type their email.
// Key handlers assigned as properties must use a block body.
var exprKeyHandler = regexp.MustCompile(`\.on(keydown|keypress|keyup|beforeinput)\s*=\s*(\([^)]*\)|[A-Za-z_$][\w$]*)\s*=>\s*[^{\s]`)

func TestKeyHandlersDoNotSwallowInput(t *testing.T) {
	js, err := assets.ReadFile("frontend/dist/app.js")
	if err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(string(js), "\n") {
		if m := exprKeyHandler.FindString(line); m != "" {
			t.Errorf("app.js:%d: key handler with an expression body %q can return false and cancel typing; use a block body { ... }", i+1, m)
		}
	}
}

func TestLoginEmailHandlerFixed(t *testing.T) {
	js, err := assets.ReadFile("frontend/dist/app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), `$("lgEmail").onkeydown = e => { if (e.key === "Enter") doLogin(); };`) {
		t.Error("login email keydown handler must only act on Enter and never return false")
	}
}

func TestExprKeyHandlerPattern(t *testing.T) {
	bad := []string{
		`$("lgEmail").onkeydown = e => e.key === "Enter" && doLogin();`,
		`x.onkeypress = (e) => e.key !== "a";`,
	}
	good := []string{
		`$("lgEmail").onkeydown = e => { if (e.key === "Enter") doLogin(); };`,
		`$("addSym").onkeydown = e => {`,
		`$("searchBox").oninput = () => renderList({});`,
	}
	for _, s := range bad {
		if !exprKeyHandler.MatchString(s) {
			t.Errorf("should flag %q", s)
		}
	}
	for _, s := range good {
		if exprKeyHandler.MatchString(s) {
			t.Errorf("should not flag %q", s)
		}
	}
}
