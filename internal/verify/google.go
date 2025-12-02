package verify

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/awa/go-iap/playstore"
	"github.com/example/iap-backend/internal/config"
	"google.golang.org/api/androidpublisher/v3"
)

type GooglePurchaseType string

const (
	PurchaseTypeInApp        GooglePurchaseType = "inapp"
	PurchaseTypeSubscription GooglePurchaseType = "subscription"
)

type GoogleVerifyResult struct {
	Type     GooglePurchaseType     `json:"type"`
	Response map[string]interface{} `json:"response"`
}

type Verifier struct {
	cfg       *config.Config
	playstore *playstore.Client
}

func NewVerifier(cfg *config.Config) *Verifier {
	return &Verifier{cfg: cfg}
}

func (v *Verifier) playstoreClient() (*playstore.Client, error) {
	if v.playstore != nil {
		return v.playstore, nil
	}

	client, err := playstore.New([]byte(v.cfg.GoogleCredsJSON))
	if err != nil {
		return nil, err
	}

	v.playstore = client
	return client, nil
}

func (v *Verifier) VerifyGoogle(ctx context.Context, productId, purchaseToken string) (map[string]interface{}, error) {
	_, err := v.playstoreClient()
	if err != nil {
		return nil, err
	}

	bts, err := json.Marshal(map[string]any{
		// any metadata you need
		"acked-from": "server",
	})
	if err != nil {
		return nil, err
	}

	developerPayload := string(bts)

	// 1️⃣ TRY IN-APP PURCHASE
	inappResp, inappErr := v.playstore.VerifyProductV2(
		ctx,
		v.cfg.AndroidPackage,
		purchaseToken,
	)

	if inappErr == nil {
		// ACK INAPP
		if err := v.playstore.AcknowledgeProduct(ctx,
			v.cfg.AndroidPackage,
			productId,
			purchaseToken,
			developerPayload,
		); err != nil {
			return nil, fmt.Errorf("ack product failed: %w", err)
		}

		return convertToMap(&GoogleVerifyResult{
			Type:     PurchaseTypeInApp,
			Response: convertToMap(inappResp),
		}), nil
	}

	// 2️⃣ TRY SUBSCRIPTION
	subResp, subErr := v.playstore.VerifySubscriptionV2(
		ctx,
		v.cfg.AndroidPackage,
		purchaseToken,
	)

	if subErr == nil {
		// ACK SUBSCRIPTION
		acknowledgeRequest := &androidpublisher.SubscriptionPurchasesAcknowledgeRequest{DeveloperPayload: developerPayload}
		if err := v.playstore.AcknowledgeSubscription(ctx,
			v.cfg.AndroidPackage,
			productId,
			purchaseToken,
			acknowledgeRequest,
		); err != nil {
			return nil, fmt.Errorf("ack subscription failed: %w", err)
		}

		return convertToMap(&GoogleVerifyResult{
			Type:     PurchaseTypeSubscription,
			Response: convertToMap(subResp),
		}), nil
	}

	// 3️⃣ BOTH FAILED
	return nil, fmt.Errorf(
		"google verify failed: inapp=%v subscription=%v",
		inappErr,
		subErr,
	)
}

func convertToMap(v interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	b, _ := json.Marshal(v)
	json.Unmarshal(b, &out)
	return out
}
