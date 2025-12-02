package config

import (
	"os"
)

type Config struct {
	DatabaseURL       string
	BindAddr          string
	GoogleCredsJSON   string // path or raw JSON
	AndroidPackage    string
	AppleSharedSecret string
	AppleVerifyURL    string

	// App Store Server API (v2) config
	AppStoreKeyID      string // Key ID from App Store Connect (eg. ABCD1234)
	AppStoreIssuerID   string // Issuer ID (UUID)
	AppStorePrivateKey string // Contents of the .p8 private key
	AppStoreBundleID   string // Your app bundle id (eg. com.example.app)
	AppStoreBaseURL    string // e.g. https://api.storekit.itunes.apple.com
}

func LoadFromEnv() *Config {
	c := &Config{
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		BindAddr:          envOr("BIND_ADDR", ":8080"),
		GoogleCredsJSON:   os.Getenv("GOOGLE_CREDS_JSON"),
		AndroidPackage:    os.Getenv("ANDROID_PACKAGE"),
		AppleSharedSecret: os.Getenv("APPLE_SHARED_SECRET"),
		AppleVerifyURL:    envOr("APPLE_VERIFY_URL", "https://buy.itunes.apple.com/verifyReceipt"),

		AppStoreKeyID:      os.Getenv("APPSTORE_KEY_ID"),
		AppStoreIssuerID:   os.Getenv("APPSTORE_ISSUER_ID"),
		AppStorePrivateKey: os.Getenv("APPSTORE_PRIVATE_KEY"),
		AppStoreBaseURL:    envOr("APPSTORE_BASE_URL", "https://api.storekit.itunes.apple.com"),
	}
	return c
}

func envOr(k, d string) string {
	v := os.Getenv(k)
	if v == "" {
		return d
	}
	return v
}
