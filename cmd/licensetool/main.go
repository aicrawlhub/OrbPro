// Command licensetool is the publisher's offline tool for StockPro's signed files.
// It never runs inside the app and needs no server.
//
//	licensetool keygen                         # prints a new key pair (keep the private key secret)
//	licensetool licence -email a@b.in -days 31 [-device ID] [-plan PRO]
//	licensetool pricing -version 2 -price 99 -gst 18 -checkout https://...
//	licensetool verify  -file licence.txt      # checks a licence or pricing file
//
// The private key is read from STOCKPRO_SIGNING_KEY; the public key for verify
// from STOCKPRO_PUBLIC_KEY.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
)

func main() {
	if err := run(os.Args[1:], os.Getenv, time.Now, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "licensetool:", err)
		os.Exit(1)
	}
}

func run(args []string, env func(string) string, now func() time.Time, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: licensetool keygen | licence | pricing | verify")
	}
	switch args[0] {
	case "keygen":
		pub, priv, err := licence.GenerateKey()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "PUBLIC  (GitHub variable LICENCE_PUBLIC_KEY): %s\nPRIVATE (keep secret, STOCKPRO_SIGNING_KEY):   %s\n", pub, priv)
		return nil
	case "licence":
		fs := flag.NewFlagSet("licence", flag.ContinueOnError)
		email := fs.String("email", "", "customer email")
		days := fs.Int("days", 31, "validity in days")
		device := fs.String("device", "", "device id (empty: any device)")
		plan := fs.String("plan", licence.PlanPro, "PRO or FREE")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if !strings.Contains(*email, "@") || *days <= 0 {
			return errors.New("need -email and a positive -days")
		}
		id := make([]byte, 8)
		_, _ = rand.Read(id)
		t := now().UTC()
		l := licence.Licence{ID: hex.EncodeToString(id), Email: strings.ToLower(*email), Plan: strings.ToUpper(*plan),
			DeviceID: *device, IssuedAt: t, ExpiresAt: t.AddDate(0, 0, *days)}
		env1, err := licence.Sign(l, env("STOCKPRO_SIGNING_KEY"))
		if err != nil {
			return err
		}
		key, _ := licence.Key(env1)
		fmt.Fprintln(out, key)
		return nil
	case "pricing":
		fs := flag.NewFlagSet("pricing", flag.ContinueOnError)
		ver := fs.Int("version", 1, "pricing version (must increase)")
		price := fs.Float64("price", 99, "monthly price in INR before GST")
		gst := fs.Float64("gst", 18, "GST percent")
		checkout := fs.String("checkout", "", "payment page URL")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		p := licence.DefaultPricing()
		p.Version, p.PriceINR, p.GSTPct, p.CheckoutURL, p.UpdatedAt = *ver, *price, *gst, *checkout, now().UTC()
		s, err := licence.Sign(p, env("STOCKPRO_SIGNING_KEY"))
		if err != nil {
			return err
		}
		fmt.Fprintln(out, s)
		return nil
	case "verify":
		fs := flag.NewFlagSet("verify", flag.ContinueOnError)
		file := fs.String("file", "", "licence key or pricing file")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		b, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		var v map[string]any
		if err := licence.Open(string(b), env("STOCKPRO_PUBLIC_KEY"), &v); err != nil {
			return err
		}
		fmt.Fprintf(out, "valid signature: %v\n", v)
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}
