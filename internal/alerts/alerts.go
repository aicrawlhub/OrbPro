// Package alerts sends breakout alerts to the desktop, ntfy and Telegram.
package alerts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Settings selects the channels.
type Settings struct {
	Desktop       bool
	NtfyTopic     string
	TelegramToken string
	TelegramChat  string
}

// Runner starts a command without waiting; tests replace it.
type Runner func(name string, args ...string) error

// Dispatcher fans an alert out to every configured channel.
type Dispatcher struct {
	HTTP         *http.Client
	NtfyBase     string // https://ntfy.sh
	TelegramBase string // https://api.telegram.org
	GOOS         string
	Run          Runner
}

// New returns a dispatcher for the current OS.
func New() *Dispatcher {
	return &Dispatcher{
		HTTP: &http.Client{Timeout: 5 * time.Second}, NtfyBase: "https://ntfy.sh",
		TelegramBase: "https://api.telegram.org", GOOS: runtime.GOOS, Run: startHidden,
	}
}

// Send delivers the alert on all channels in the background. Errors are
// collected and returned by Wait, so a slow channel never blocks the scanner.
func (d *Dispatcher) Send(s Settings, title, body string) <-chan error {
	errs := make(chan error, 3)
	var wg sync.WaitGroup
	if s.Desktop {
		if err := d.desktop(title, body); err != nil {
			errs <- err
		}
	}
	if t := strings.TrimSpace(s.NtfyTopic); t != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.ntfy(t, title, body); err != nil {
				errs <- err
			}
		}()
	}
	if tok, cid := strings.TrimSpace(s.TelegramToken), strings.TrimSpace(s.TelegramChat); tok != "" && cid != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := d.telegram(tok, cid, title, body); err != nil {
				errs <- err
			}
		}()
	}
	go func() { wg.Wait(); close(errs) }()
	return errs
}

// DesktopCommand returns the OS command that shows a notification.
func DesktopCommand(goos, title, body string) (string, []string) {
	switch goos {
	case "windows":
		clean := func(s string) string { return strings.NewReplacer("'", "", "`", "", "$", "").Replace(s) }
		ps := fmt.Sprintf("[void][System.Reflection.Assembly]::LoadWithPartialName('System.Windows.Forms');"+
			"$n=New-Object System.Windows.Forms.NotifyIcon;$n.Icon=[System.Drawing.SystemIcons]::Information;"+
			"$n.Visible=$true;$n.ShowBalloonTip(5000,'%s','%s',[System.Windows.Forms.ToolTipIcon]::Info);Start-Sleep -s 6",
			clean(title), clean(body))
		return "powershell", []string{"-NoProfile", "-WindowStyle", "Hidden", "-Command", ps}
	case "darwin":
		q := func(s string) string { return strings.NewReplacer(`"`, "", `\`, "").Replace(s) }
		return "osascript", []string{"-e", fmt.Sprintf(`display notification "%s" with title "%s"`, q(body), q(title))}
	default:
		return "notify-send", []string{title, body}
	}
}

func (d *Dispatcher) desktop(title, body string) error {
	name, args := DesktopCommand(d.GOOS, title, body)
	return d.Run(name, args...)
}

func (d *Dispatcher) ntfy(topic, title, body string) error {
	req, err := http.NewRequest(http.MethodPost, d.NtfyBase+"/"+url.PathEscape(topic), strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Title", title)
	req.Header.Set("Priority", "high")
	return d.expectOK(req)
}

func (d *Dispatcher) telegram(token, chat, title, body string) error {
	form := url.Values{"chat_id": {chat}, "text": {"*" + title + "*\n" + body}, "parse_mode": {"Markdown"}}
	req, err := http.NewRequest(http.MethodPost, d.TelegramBase+"/bot"+token+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return d.expectOK(req)
}

func (d *Dispatcher) expectOK(req *http.Request) error {
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("alerts: %s returned %d", req.URL.Host, resp.StatusCode)
	}
	return nil
}

// DetectTelegramChat reads the bot's latest update to find the user's chat id
// after they press Start in Telegram. It returns "" when none is found.
func (d *Dispatcher) DetectTelegramChat(ctx context.Context, token string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.TelegramBase+"/bot"+strings.TrimSpace(token)+"/getUpdates", nil)
	if err != nil {
		return "", err
	}
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var r struct {
		Result []struct {
			Message *struct {
				Chat struct{ ID int64 } `json:"chat"`
			} `json:"message"`
			MyChatMember *struct {
				Chat struct{ ID int64 } `json:"chat"`
			} `json:"my_chat_member"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", err
	}
	for i := len(r.Result) - 1; i >= 0; i-- {
		it := r.Result[i]
		if it.Message != nil && it.Message.Chat.ID != 0 {
			return strconv.FormatInt(it.Message.Chat.ID, 10), nil
		}
		if it.MyChatMember != nil && it.MyChatMember.Chat.ID != 0 {
			return strconv.FormatInt(it.MyChatMember.Chat.ID, 10), nil
		}
	}
	return "", nil
}

// startHidden starts a command without a console window and reaps it in the background.
func startHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
