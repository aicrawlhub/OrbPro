package alerts

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestDesktopCommand(t *testing.T) {
	n, a := DesktopCommand("windows", "T'it", "B$ody")
	if n != "powershell" || strings.Contains(a[4], "T'it") || !strings.Contains(a[4], "Tit") {
		t.Fatal(a)
	}
	n, a = DesktopCommand("darwin", `T"`, `B\`)
	if n != "osascript" || a[1] != `display notification "B" with title "T"` {
		t.Fatal(a)
	}
	if n, a = DesktopCommand("linux", "t", "b"); n != "notify-send" || a[0] != "t" {
		t.Fatal(n)
	}
}

func TestSend(t *testing.T) {
	var mu sync.Mutex
	hits := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		hits[r.URL.Path] = r.Header.Get("Title") + "|" + string(b)
		mu.Unlock()
		if strings.Contains(r.URL.Path, "fail") {
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	var ran []string
	d := New()
	d.HTTP, d.NtfyBase, d.TelegramBase, d.GOOS = srv.Client(), srv.URL, srv.URL, "linux"
	d.Run = func(name string, args ...string) error { ran = append(ran, name); return nil }
	var errs []error
	for e := range d.Send(Settings{Desktop: true, NtfyTopic: "topic", TelegramToken: "tok", TelegramChat: "1"}, "Breakout", "TCS") {
		errs = append(errs, e)
	}
	if len(errs) != 0 || len(ran) != 1 || hits["/topic"] != "Breakout|TCS" || !strings.Contains(hits["/bottok/sendMessage"], "chat_id=1") {
		t.Fatal(errs, ran, hits)
	}
	d.Run = func(string, ...string) error { return errors.New("no notifier") }
	errs = nil
	for e := range d.Send(Settings{Desktop: true, NtfyTopic: "fail", TelegramToken: "fail", TelegramChat: "1"}, "a", "b") {
		errs = append(errs, e)
	}
	if len(errs) != 3 {
		t.Fatal(errs)
	}
	for range d.Send(Settings{TelegramToken: "only-token"}, "a", "b") {
		t.Fatal("telegram without chat id must not send")
	}
	d.NtfyBase = "::bad"
	d.TelegramBase = "::bad"
	errs = nil
	for e := range d.Send(Settings{NtfyTopic: "x", TelegramToken: "t", TelegramChat: "1"}, "a", "b") {
		errs = append(errs, e)
	}
	if len(errs) != 2 {
		t.Fatal("bad urls", errs)
	}
	d.NtfyBase = "http://127.0.0.1:1"
	for e := range d.Send(Settings{NtfyTopic: "x"}, "a", "b") {
		if e == nil {
			t.Fatal("refused")
		}
	}
}

func TestDetectTelegramChat(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
	defer srv.Close()
	d := &Dispatcher{HTTP: srv.Client(), TelegramBase: srv.URL}
	ctx := context.Background()
	for in, want := range map[string]string{
		`{"result":[{"message":{"chat":{"id":5}}},{"message":{"chat":{"id":42}}}]}`: "42",
		`{"result":[{"my_chat_member":{"chat":{"id":-7}}}]}`:                        "-7",
		`{"result":[{"message":{"chat":{"id":0}}}]}`:                                "",
		`{"result":[]}`: "",
	} {
		body = in
		if got, err := d.DetectTelegramChat(ctx, "tok"); err != nil || got != want {
			t.Errorf("%s -> %q %v", in, got, err)
		}
	}
	body = "not json"
	if _, err := d.DetectTelegramChat(ctx, "t"); err == nil {
		t.Fatal("bad json")
	}
	d.TelegramBase = "::bad"
	if _, err := d.DetectTelegramChat(ctx, "t"); err == nil {
		t.Fatal("bad url")
	}
	d.TelegramBase = "http://127.0.0.1:1"
	if _, err := d.DetectTelegramChat(ctx, "t"); err == nil {
		t.Fatal("refused")
	}
}

func TestStartHidden(t *testing.T) {
	if err := startHidden("this-command-does-not-exist-stockpro"); err == nil {
		t.Fatal("missing command")
	}
	if err := startHidden("true"); err != nil {
		t.Fatal(err)
	}
}
