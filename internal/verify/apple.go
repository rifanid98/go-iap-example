package verify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/awa/go-iap/appstore/api"
)

// VerifyApple - verify an App Store transaction using go-iap App Store API helper.
// It follows the recommended flow: try production endpoint first, on TransactionIdNotFoundError (4040010) retry sandbox.
func (v *Verifier) VerifyApple(ctx context.Context, transactionId string) (map[string]interface{}, error) {
	cfg := &api.StoreConfig{
		KeyContent: []byte(v.cfg.AppStorePrivateKey),
		KeyID:      v.cfg.AppStoreKeyID,
		BundleID:   v.cfg.AppStoreBundleID,
		Issuer:     v.cfg.AppStoreIssuerID,
		Sandbox:    false,
	}

	client := api.NewStoreClient(cfg)

	resp, err := client.GetTransactionInfo(ctx, transactionId)
	if err != nil {
		// If transaction not found in production, retry sandbox per Apple's recommendation
		if strings.Contains(err.Error(), "4040010") || strings.Contains(err.Error(), "Transaction id not found") {
			// retry with sandbox
			cfg.Sandbox = true
			client = api.NewStoreClient(cfg)
			resp, err = client.GetTransactionInfo(ctx, transactionId)
			if err != nil {
				return nil, fmt.Errorf("transaction not found in both environments: %w", err)
			}
		} else {
			return nil, fmt.Errorf("get transaction info error: %w", err)
		}
	}

	// Parse the signed transaction info returned by App Store (JWS). This returns a Transaction object.
	stx, err := client.ParseSignedTransaction(resp.SignedTransactionInfo)
	if err != nil {
		return nil, fmt.Errorf("parse signed transaction: %w", err)
	}

	// Convert to map for storage in rawResponse
	b, _ := json.Marshal(stx)
	var out map[string]interface{}
	json.Unmarshal(b, &out)
	// attach original response metadata
	out["environment"] = func() string {
		if cfg.Sandbox {
			return "Sandbox"
		}
		return "Production"
	}()
	out["response_received_at"] = time.Now().UTC().Format(time.RFC3339)
	return out, nil
}
