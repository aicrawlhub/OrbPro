// Command licensetool is the publisher's offline tool for StockPro's signed files.
// It never runs inside the app and needs no server.
//
//	licensetool keygen                         # prints a new key pair (keep the private key secret)
//	licensetool licence -email a@b.in -days 31 [-device ID] [-plan PRO]
//	licensetool pricing -version 2 -price 99 -checkout https://...
//	licensetool verify  -file licence.txt      # checks a licence or pricing file
//	licensetool update  -version 0.1.7 -base https://host/dir/ build/bin/*  # signed update.json
//
// The private key is read from STOCKPRO_SIGNING_KEY; the public key for verify
// from STOCKPRO_PUBLIC_KEY. The update manifest is signed with a separate key,
// UPDATE_SIGNING_KEY (make one with keygen), so CI never holds the licence key.
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Artificial-Unintellegence/OrbPro/internal/licence"
	"github.com/Artificial-Unintellegence/OrbPro/internal/update"
)

func main() {
	if err := run(os.Args[1:], os.Getenv, time.Now, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "licensetool:", err)
		os.Exit(1)
	}
}

func run(args []string, env func(string) string, now func() time.Time, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: licensetool keygen | licence | pricing | verify | update")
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
		gst := fs.Float64("gst", 0, "GST percent (0 = no GST charged)")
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
	case "update":
		fs := flag.NewFlagSet("update", flag.ContinueOnError)
		ver := fs.String("version", "", "version being published")
		base := fs.String("base", "", "URL prefix the installers are downloaded from")
		notes := fs.String("notes", "", "release notes shown in the app")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *ver == "" || !strings.HasPrefix(*base, "https://") || fs.NArg() == 0 {
			return errors.New("need -version, an https -base and installer files")
		}
		m := update.Manifest{Version: *ver, PublishedAt: now().UTC(), Notes: *notes, Assets: map[string]update.Asset{}}
		for _, f := range fs.Args() {
			key := assetPlatform(filepath.Base(f))
			if key == "" {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(b)
			m.Assets[key] = update.Asset{URL: strings.TrimSuffix(*base, "/") + "/" + filepath.Base(f),
				SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b))}
		}
		if len(m.Assets) == 0 {
			return errors.New("no recognised installers among the files")
		}
		s, err := licence.Sign(m, env("UPDATE_SIGNING_KEY"))
		if err != nil {
			return err
		}
		fmt.Fprintln(out, s)
		return nil
	}
	return fmt.Errorf("unknown command %q", args[0])
}

// assetPlatform maps an installer file name from CI to its manifest key.
func assetPlatform(name string) string {
	switch {
	case strings.HasSuffix(name, "-windows-amd64-setup.exe"):
		return "windows-amd64"
	case strings.HasSuffix(name, "-windows-386-setup.exe"):
		return "windows-386"
	case strings.HasSuffix(name, "-windows-arm64-setup.exe"):
		return "windows-arm64"
	case strings.HasSuffix(name, ".dmg"):
		return "darwin-universal"
	case strings.HasSuffix(name, "_amd64.deb"):
		return "linux-amd64"
	case strings.HasSuffix(name, "_arm64.deb"):
		return "linux-arm64"
	}
	return ""
}
