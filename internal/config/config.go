// Package config stores the user's settings as JSON in the per-user config folder.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/Artificial-Unintellegence/OrbPro/internal/market"
	"github.com/Artificial-Unintellegence/OrbPro/internal/orb"
)

// Settings is everything the user can change.
type Settings struct {
	CapitalINR       float64     `json:"capital_inr"`
	MaxRiskINR       float64     `json:"max_risk_inr"`
	TopN             int         `json:"top_n"`
	PoolSize         int         `json:"screener_pool_size"`
	MinVolume        int64       `json:"min_volume"`
	MinPrice         float64     `json:"min_price"`
	Filters          orb.Filters `json:"filters"`
	Universe         []string    `json:"universe"`
	UserScripts      []string    `json:"user_scripts"`
	Broker           string      `json:"broker"`
	Theme            string      `json:"theme"` // dark or light
	TourDone         bool        `json:"tour_done"`
	DesktopAlerts    bool        `json:"desktop_alerts"`
	SoundAlerts      bool        `json:"sound_alerts"`
	NtfyTopic        string      `json:"ntfy_topic"`
	TelegramToken    string      `json:"telegram_bot_token"`
	TelegramChatID   string      `json:"telegram_chat_id"`
	AutoEODReport    bool        `json:"auto_eod_report"`
	TelemetryConsent *bool       `json:"telemetry_consent"` // nil until the user answers
}

// DefaultUniverse is the prototype's fallback list of liquid NSE names.
var DefaultUniverse = []string{
	"RELIANCE", "TCS", "HDFCBANK", "ICICIBANK", "INFY", "SBIN", "BHARTIARTL", "ITC", "LT", "AXISBANK",
	"KOTAKBANK", "HINDUNILVR", "BAJFINANCE", "MARUTI", "SUNPHARMA", "TATAMOTORS", "NTPC", "M&M", "HCLTECH",
	"ULTRACEMCO", "POWERGRID", "TATASTEEL", "TITAN", "ADANIPORTS", "ADANIENT", "ASIANPAINT", "BAJAJFINSV",
	"WIPRO", "JSWSTEEL", "TECHM", "HINDALCO", "GRASIM", "ONGC", "COALINDIA", "BPCL", "CIPLA", "DRREDDY",
	"DIVISLAB", "APOLLOHOSP", "EICHERMOT", "HEROMOTOCO", "BAJAJ-AUTO", "INDUSINDBK", "BRITANNIA", "NESTLEIND",
	"TATACONSUM", "TRENT", "BEL", "HAL", "ZOMATO", "SUZLON", "IRCTC", "PFC", "RECLTD", "BHEL", "GAIL", "IOC",
	"DLF", "GODREJCP", "DABUR", "HAVELLS", "PIDILITIND", "SIEMENS", "ABB", "CGPOWER", "POLYCAB", "CHOLAFIN",
	"BANKBARODA", "PNB", "CANBK", "UNIONBANK", "IDFCFIRSTB", "FEDERALBNK", "AUBANK", "LUPIN", "AUROPHARMA",
	"TORNTPHARM", "TVSMOTOR", "MOTHERSON", "INDHOTEL", "MAZDOCK", "COCHINSHIP", "RVNL", "IRFC", "NHPC",
	"SJVN", "TATAPOWER", "JSWENERGY", "DIXON", "PERSISTENT",
}

// Defaults returns the out-of-the-box settings (prototype values).
func Defaults() Settings {
	u := make([]string, len(DefaultUniverse))
	for i, s := range DefaultUniverse {
		u[i] = market.NormalizeSymbol(s)
	}
	return Settings{
		CapitalINR: 100000, MaxRiskINR: 1000, TopN: 25, PoolSize: 30, MinVolume: 300000, MinPrice: 20,
		Filters: orb.Filters{
			RequirePrevDayGreen: true, RequireAboveVWAP: true, RequireEMABullish: true,
			RequireDailyUptrend: true, MinRVOL: 1.1, MaxRSI: 78,
		},
		Universe: u, UserScripts: []string{}, Broker: "zerodha", Theme: "dark",
		DesktopAlerts: true, SoundAlerts: true, AutoEODReport: true,
	}
}

// Store loads and saves Settings at Path. It is safe for concurrent use.
type Store struct {
	Path string
	mu   sync.Mutex
	s    Settings
}

// Dir returns the app data folder (for example ~/Library/Application Support/StockPro).
// The STOCKPRO_HOME environment variable overrides it, which tests and local runs use.
func Dir() (string, error) {
	if d := os.Getenv("STOCKPRO_HOME"); d != "" {
		return d, os.MkdirAll(d, 0o700)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(base, "StockPro")
	return d, os.MkdirAll(d, 0o700)
}

// Open reads settings from path, falling back to defaults for a missing or
// unreadable file. Fields absent from the file keep their defaults.
func Open(path string) *Store {
	st := &Store{Path: path, s: Defaults()}
	if b, err := os.ReadFile(path); err == nil {
		s := Defaults()
		if json.Unmarshal(b, &s) == nil {
			st.s = s
		}
	}
	return st
}

// Get returns a copy of the settings.
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	s.Universe = append([]string(nil), st.s.Universe...)
	s.UserScripts = append([]string(nil), st.s.UserScripts...)
	return s
}

// Update applies fn to the settings and saves them atomically.
func (st *Store) Update(fn func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	fn(&s)
	if err := WriteJSON(st.Path, s); err != nil {
		return err
	}
	st.s = s
	return nil
}

// WriteJSON writes v to path via a temporary file and rename, so a crash never
// leaves a half-written file.
func WriteJSON(path string, v any) error {
	if path == "" {
		return errors.New("config: empty path")
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
