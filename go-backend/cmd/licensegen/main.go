package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: licensegen <keygen|sign|verify> [flags]")
		os.Exit(2)
	}
	sub := os.Args[1]
	switch sub {
	case "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fmt.Fprintf(os.Stderr, "keygen failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("PUBLIC_KEY=%s\n", base64.StdEncoding.EncodeToString(pub))
		fmt.Printf("PRIVATE_KEY=%s\n", base64.StdEncoding.EncodeToString(priv))
	case "sign":
		fs := flag.NewFlagSet("sign", flag.ExitOnError)
		privB64 := fs.String("private-key", "", "Base64 Ed25519 private key")
		licID := fs.String("license-id", "lic-enterprise-001", "License ID")
		customer := fs.String("customer", "Enterprise Customer", "Customer name")
		edition := fs.String("edition", "enterprise", "community|pro|enterprise|oem")
		days := fs.Int("days", 365, "Validity days from now")
		grace := fs.Int("grace-days", 14, "Grace period days (0..90)")
		fp := fs.String("fingerprint", "", "Optional machine fingerprint")
		maxUsers := fs.Int("max-users", 100, "Max users (0=unlimited)")
		maxKBs := fs.Int("max-kbs", 50, "Max KBs (0=unlimited)")
		maxDocs := fs.Int("max-documents", 50000, "Max documents (0=unlimited)")
		_ = fs.Parse(os.Args[2:])

		privBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(*privB64))
		if err != nil || len(privBytes) != ed25519.PrivateKeySize {
			fmt.Fprintln(os.Stderr, "invalid --private-key")
			os.Exit(1)
		}
		now := time.Now().UTC()
		payload := adminstore.LicensePayload{
			LicenseID:          *licID,
			CustomerName:       *customer,
			Edition:            strings.ToLower(strings.TrimSpace(*edition)),
			IssuedAt:           now.Format(time.RFC3339),
			ExpiresAt:          now.Add(time.Duration(*days) * 24 * time.Hour).Format(time.RFC3339),
			GraceDays:          *grace,
			MachineFingerprint: strings.TrimSpace(*fp),
			Quotas: adminstore.LicenseQuotas{
				MaxUsers:     *maxUsers,
				MaxKBs:       *maxKBs,
				MaxDocuments: *maxDocs,
				MaxStorageGB: 500,
			},
			Features: map[string]bool{
				"wiki_mode":      true,
				"mcp_server":     true,
				"shared_spaces":  true,
				"graph_3d":       true,
				"parser_cloud":   true,
				"im_webhooks":    true,
				"ai_automations": true,
				"white_label":    *edition == "enterprise" || *edition == "oem",
			},
		}
		rawPayload, _ := json.Marshal(payload)
		sig := ed25519.Sign(ed25519.PrivateKey(privBytes), rawPayload)
		token := adminstore.LicenseTokenPrefix + base64.RawURLEncoding.EncodeToString(rawPayload) + "." + base64.RawURLEncoding.EncodeToString(sig)
		fmt.Println(token)
	case "verify":
		fs := flag.NewFlagSet("verify", flag.ExitOnError)
		pubB64 := fs.String("public-key", "", "Base64 Ed25519 public key")
		token := fs.String("token", "", "GI1.<payload>.<sig> license token")
		fp := fs.String("fingerprint", "", "Current machine fingerprint")
		_ = fs.Parse(os.Args[2:])

		_, eff, err := adminstore.VerifyLicenseTokenOffline(*token, *pubB64, *fp, time.Now().UTC())
		if err != nil {
			fmt.Fprintf(os.Stderr, "verification failed: %v\n", err)
			os.Exit(1)
		}
		out, _ := json.MarshalIndent(eff, "", "  ")
		fmt.Println(string(out))
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", sub)
		os.Exit(2)
	}
}
