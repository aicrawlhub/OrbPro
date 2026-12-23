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

// Audit of everything else that could stop typing in the login email field:
// attributes on the input, CSS that blocks input or turns it into a window
// drag region, and global key listeners that cancel keys.
func TestLoginEmailInputEditable(t *testing.T) {
	read := func(p string) string {
		b, err := assets.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	html, css, js := read("frontend/dist/index.html"), read("frontend/dist/style.css"), read("frontend/dist/app.js")

	tag := regexp.MustCompile(`<input id="lgEmail"[^>]*>`).FindString(html)
	if tag == "" {
		t.Fatal("login email input not found")
	}
	for _, attr := range []string{"readonly", "disabled", "maxlength", "pattern", "inert"} {
		if strings.Contains(tag, attr) {
			t.Errorf("login email input has %q: %s", attr, tag)
		}
	}
	if strings.Contains(html, "inert") || strings.Contains(html, "--wails-draggable") {
		t.Error("index.html must not mark containers inert or draggable")
	}
	for _, bad := range []string{"user-select:none", "user-select: none", "app-region", "--wails-draggable"} {
		if strings.Contains(css, bad) {
			t.Errorf("style.css contains %q, which can block typing in inputs", bad)
		}
	}
	// pointer-events:none is allowed only on non-interactive layers.
	for _, line := range strings.Split(css, "\n") {
		if strings.Contains(line, "pointer-events:none") && !strings.HasPrefix(line, "#ohlcTip") && !strings.HasPrefix(line, ".tour{") {
			t.Errorf("unexpected pointer-events:none: %s", line)
		}
	}
	// Every preventDefault must be tied to a specific key.
	for i, line := range strings.Split(js, "\n") {
		if strings.Contains(line, "preventDefault") && !strings.Contains(line, "e.key ===") {
			t.Errorf("app.js:%d: preventDefault not tied to a specific key: %s", i+1, strings.TrimSpace(line))
		}
	}
	// The global keydown listener only reacts to Escape.
	if !strings.Contains(js, "document.addEventListener(\"keydown\", e => {\n    if (e.key !== \"Escape\") return;") {
		t.Error("global keydown listener must return early for every key except Escape")
	}
	if strings.Count(js, `addEventListener("keydown"`) != 1 || strings.Contains(js, `addEventListener("keypress"`) || strings.Contains(js, `addEventListener("beforeinput"`) {
		t.Error("unexpected extra global key listener")
	}
}
