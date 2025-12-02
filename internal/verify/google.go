package verify

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/example/iap-backend/internal/config"
	"google.golang.org/api/androidpublisher/v3"
	"google.golang.org/api/option"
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
	cfg     *config.Config
	service *androidpublisher.Service
}

func NewVerifier(cfg *config.Config) *Verifier {
	return &Verifier{cfg: cfg}
}

// lazy init Google API service
func (v *Verifier) googleService(ctx context.Context) (*androidpublisher.Service, error) {
	if v.service != nil {
		return v.service, nil
	}

	svc, err := androidpublisher.NewService(ctx,
		option.WithCredentialsJSON([]byte(v.cfg.GoogleCredsJSON)),
	)
	if err != nil {
		return nil, fmt.Errorf("google client init: %w", err)
	}

	v.service = svc
	return svc, nil
}

// VerifyGoogle verifies + acknowledges Google Play purchases (inapp or subscription)
func (v *Verifier) VerifyGoogle(ctx context.Context, productId, purchaseToken string) (map[string]any, error) {
	svc, err := v.googleService(ctx)
	if err != nil {
		return nil, err
	}

	// 1️⃣ try in-app / one-time purchase
	inappCall := svc.Purchases.Products.Get(v.cfg.AndroidPackage, productId, purchaseToken)
	inappResp, inappErr := inappCall.Context(ctx).Do()

	if inappErr == nil {
		// ACK in-app purchase
		ackErr := v.ackInApp(ctx, svc, productId, purchaseToken)
		if ackErr != nil {
			return nil, fmt.Errorf("ack inapp failed: %w", ackErr)
		}

		out := convertToMap(inappResp)
		return convertToMap(&GoogleVerifyResult{
			Type:     PurchaseTypeInApp,
			Response: out,
		}), nil
	}

	// 2️⃣ try subscription
	subCall := svc.Purchases.Subscriptions.Get(v.cfg.AndroidPackage, productId, purchaseToken)
	subResp, subErr := subCall.Context(ctx).Do()

	if subErr == nil {
		// ACK subscription
		ackErr := v.ackSubscription(ctx, svc, productId, purchaseToken)
		if ackErr != nil {
			return nil, fmt.Errorf("ack subscription failed: %w", ackErr)
		}

		out := convertToMap(subResp)
		return convertToMap(&GoogleVerifyResult{
			Type:     PurchaseTypeSubscription,
			Response: out,
		}), nil
	}

	// 3️⃣ both failed → invalid purchase token
	return nil, fmt.Errorf("google verify failed: inapp=%v subscription=%v", inappErr, subErr)
}

func (v *Verifier) ackInApp(ctx context.Context, svc *androidpublisher.Service, productId, token string) error {
	req := &androidpublisher.ProductPurchasesAcknowledgeRequest{
		DeveloperPayload: "server-ack",
	}

	err := svc.Purchases.Products.Acknowledge(
		v.cfg.AndroidPackage,
		productId,
		token,
		req,
	).Context(ctx).Do()
	return err
}

func (v *Verifier) ackSubscription(ctx context.Context, svc *androidpublisher.Service, subscriptionId, token string) error {
	req := &androidpublisher.SubscriptionPurchasesAcknowledgeRequest{
		DeveloperPayload: "server-ack",
	}

	err := svc.Purchases.Subscriptions.Acknowledge(
		v.cfg.AndroidPackage,
		subscriptionId,
		token,
		req,
	).Context(ctx).Do()

	return err
}

func convertToMap(v interface{}) map[string]interface{} {
	out := map[string]interface{}{}
	b, _ := json.Marshal(v)
	json.Unmarshal(b, &out)
	return out
}
