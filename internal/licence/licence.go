// Package licence verifies signed licence and pricing files offline.
//
// There is no licence server. A licence is a small JSON document signed with
// Ed25519; the app holds only the public key, so a licence cannot be forged
// or edited without the private key (kept by the publisher, never in the app).
// The pricing file in the bucket is signed the same way.
package licence

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Errors returned by Verify.
var (
	ErrMalformed = errors.New("licence: malformed")
	ErrSignature = errors.New("licence: bad signature")
	ErrDevice    = errors.New("licence: issued for another device")
	ErrExpired   = errors.New("licence: expired")
	ErrNoKey     = errors.New("licence: no public key configured")
)

// OfflineGrace is how long a licence keeps working past its expiry when the
// app could not reach the bucket to refresh it (spec: 72 hours).
const OfflineGrace = 72 * time.Hour

// Plans.
const (
	PlanFree = "FREE"
	PlanPro  = "PRO"
)

// Licence is the signed payload.
type Licence struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Plan      string    `json:"plan"`
	DeviceID  string    `json:"device_id,omitempty"` // empty = any device
	IssuedAt  time.Time `json:"issued_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Envelope is the on-disk and on-wire form: base64 payload plus signature.
type Envelope struct {
	Payload string `json:"payload"`
	Sig     string `json:"sig"`
}

// GenerateKey creates a new signing key pair (publisher side only).
func GenerateKey() (pub, priv string, err error) {
	p, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	return base64.StdEncoding.EncodeToString(p), base64.StdEncoding.EncodeToString(k), nil
}

// Sign wraps any JSON-encodable value in a signed envelope string.
func Sign(v any, privB64 string) (string, error) {
	k, err := base64.StdEncoding.DecodeString(privB64)
	if err != nil || len(k) != ed25519.PrivateKeySize {
		return "", errors.New("licence: bad private key")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	env := Envelope{
		Payload: base64.StdEncoding.EncodeToString(b),
		Sig:     base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(k), b)),
	}
	out, err := json.Marshal(env)
	return string(out), err
}

// Open checks the envelope's signature and decodes the payload into v.
// It accepts the JSON envelope or a compact "payload.sig" licence key.
func Open(data, pubB64 string, v any) error {
	if pubB64 == "" {
		return ErrNoKey
	}
	pub, err := base64.StdEncoding.DecodeString(pubB64)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return ErrNoKey
	}
	var env Envelope
	data = strings.TrimSpace(data)
	if strings.HasPrefix(data, "{") {
		if json.Unmarshal([]byte(data), &env) != nil {
			return ErrMalformed
		}
	} else if p, s, ok := strings.Cut(data, "."); ok {
		env = Envelope{Payload: p, Sig: s}
	} else {
		return ErrMalformed
	}
	payload, err1 := base64.StdEncoding.DecodeString(env.Payload)
	sig, err2 := base64.StdEncoding.DecodeString(env.Sig)
	if err1 != nil || err2 != nil {
		return ErrMalformed
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), payload, sig) {
		return ErrSignature
	}
	if json.Unmarshal(payload, v) != nil {
		return ErrMalformed
	}
	return nil
}

// Key renders an envelope as a compact "payload.sig" licence key users can paste.
func Key(envelopeJSON string) (string, error) {
	var env Envelope
	if err := json.Unmarshal([]byte(envelopeJSON), &env); err != nil {
		return "", ErrMalformed
	}
	return env.Payload + "." + env.Sig, nil
}

// Verify opens a licence and checks device and expiry (with offline grace).
func Verify(data, pubB64, deviceID string, now time.Time) (Licence, error) {
	var l Licence
	if err := Open(data, pubB64, &l); err != nil {
		return l, err
	}
	if l.DeviceID != "" && l.DeviceID != deviceID {
		return l, ErrDevice
	}
	if now.After(l.ExpiresAt.Add(OfflineGrace)) {
		return l, ErrExpired
	}
	return l, nil
}

// InGrace reports a licence past expiry but still inside the offline grace window.
func InGrace(l Licence, now time.Time) bool {
	return now.After(l.ExpiresAt) && !now.After(l.ExpiresAt.Add(OfflineGrace))
}

// Feature names gated by plan.
type Feature string

const (
	FeatureWatchlist  Feature = "watchlist"      // custom symbols and search
	FeatureMTFRadar   Feature = "mtf_radar"      // Gap & MTF radar with CSV export
	FeatureScaleOut   Feature = "scale_out"      // 50% @ 1.5R + 50% @ 3R simulator
	FeatureMonteCarlo Feature = "monte_carlo"    // Monte Carlo edge verdict and risk of ruin
	FeatureIndicators Feature = "indicators"     // indicator strip in the stock detail panel
	FeatureBreakout   Feature = "breakout_badge" // live breakout proximity badge in the top bar
	FeatureTopPick    Feature = "top_pick"       // #1 Top Mover (Top Conviction) card
)

// Pricing is the signed pricing file published in the bucket.
type Pricing struct {
	Version     int       `json:"version"`
	PriceINR    float64   `json:"price_inr"`
	GSTPct      float64   `json:"gst_pct"`
	CheckoutURL string    `json:"checkout_url"`
	ProFeatures []Feature `json:"pro_features"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// DefaultPricing applies when no signed pricing file is available.
func DefaultPricing() Pricing {
	return Pricing{
		Version: 0, PriceINR: 99,
		ProFeatures: []Feature{FeatureWatchlist, FeatureMTFRadar, FeatureScaleOut, FeatureMonteCarlo, FeatureIndicators, FeatureBreakout, FeatureTopPick},
	}
}

// Total is price plus GST (if any), rounded to paise.
func (p Pricing) Total() float64 {
	return float64(int64(p.PriceINR*(100+p.GSTPct)+0.5)) / 100
}

// Label renders "₹99/month", or "₹99 + GST (₹116.82/month)" once a pricing file sets GST.
func (p Pricing) Label() string {
	if p.GSTPct == 0 {
		return fmt.Sprintf("₹%g/month", p.PriceINR)
	}
	return fmt.Sprintf("₹%g + GST (₹%.2f/month)", p.PriceINR, p.Total())
}

// IsPro reports whether f is a paid feature.
func (p Pricing) IsPro(f Feature) bool {
	for _, x := range p.ProFeatures {
		if x == f {
			return true
		}
	}
	return false
}

// Entitlement is what the UI needs to know about the current plan.
type Entitlement struct {
	Plan      string    `json:"plan"`
	Email     string    `json:"email"`
	ExpiresAt time.Time `json:"expires_at"`
	InGrace   bool      `json:"in_grace"`
	Reason    string    `json:"reason,omitempty"` // why the plan is FREE when a licence exists
}

// Allows reports whether the plan can use f under pricing p.
func (e Entitlement) Allows(f Feature, p Pricing) bool {
	return e.Plan == PlanPro || !p.IsPro(f)
}
