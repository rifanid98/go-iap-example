package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/awa/go-iap/appstore"
	"github.com/example/iap-backend/internal/models"
	"github.com/example/iap-backend/internal/store"
	"github.com/example/iap-backend/internal/verify"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
	"github.com/jmoiron/sqlx"
)

type Handler struct {
	store    *store.Store
	verifier *verify.Verifier
	appStore *appstore.Client
}

func New(db *sqlx.DB, verifier *verify.Verifier) *Handler {
	return &Handler{store: store.New(db), verifier: verifier, appStore: appstore.New()}
}

// CreateProduct - POST /iap/products
func (h *Handler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	var p models.IAPProduct
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	if err := h.store.CreateProduct(ctx, &p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(&p)
}

// ListProducts - GET /iap/products
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	res, err := h.store.ListProducts(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

// UpdateProduct - PUT /iap/products/{id}
func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	var p models.IAPProduct
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.store.UpdateProduct(r.Context(), id, &p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DeleteProduct - DELETE /iap/products/{id}
func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id := mux.Vars(r)["id"]
	if err := h.store.SoftDeleteProduct(r.Context(), id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// VerifyPurchase - POST /iap/verify
// payload: { platform: "google"|"ios", purchaseToken: "", productId: "", userId: "" }
func (h *Handler) VerifyPurchase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Platform      string `json:"platform"`
		PurchaseToken string `json:"purchaseToken"`
		ProductId     string `json:"productId"`
		UserUuid      string `json:"userUuid"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	var verifyResult map[string]interface{}
	var err error
	if req.Platform == "google" {
		verifyResult, err = h.verifier.VerifyGoogle(ctx, req.ProductId, req.PurchaseToken)
	} else {
		verifyResult, err = h.verifier.VerifyApple(ctx, req.PurchaseToken)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// TODO
	// get user uuid

	// Save transaction (idempotency checks should be added here)
	tx := &models.IAPTransaction{
		UserID:        user.Uuid,
		Platform:      req.Platform,
		PurchaseToken: req.PurchaseToken,
		Status:        "success",
		RawResponse:   verifyResult,
	}
	h.store.SaveTransaction(ctx, tx)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"status": "ok", "detail": verifyResult})
}

type AppleNotificationPayload struct {
	NotificationType string                 `json:"notificationType"`
	Subtype          string                 `json:"subtype"`
	Version          string                 `json:"version"`
	SignedDate       int64                  `json:"signedDate"`
	Data             map[string]interface{} `json:"data"`
}

type AppleDecodedInfo struct {
	RenewalInfo     map[string]interface{} `json:"renewalInfo"`
	TransactionInfo map[string]interface{} `json:"transactionInfo"`
}

// AppleNotification - POST /iap/apple/notifications
func (h *Handler) AppleNotification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req struct {
		SignedPayload string `json:"signedPayload"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SignedPayload == "" {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

	// Verify signature
	var token jwt.Token
	if err := h.appStore.ParseNotificationV2(req.SignedPayload, &token); err != nil {
		http.Error(w, "invalid signature", http.StatusBadRequest)
		return
	}

	// Decode raw payload
	parts := strings.Split(req.SignedPayload, ".")
	if len(parts) != 3 {
		http.Error(w, "invalid JWS format", http.StatusBadRequest)
		return
	}

	decoded, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		http.Error(w, "cannot decode payload", http.StatusBadRequest)
		return
	}

	// Parse main payload
	var payload AppleNotificationPayload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		http.Error(w, "invalid payload structure", http.StatusBadRequest)
		return
	}

	// Decode renewalInfo & transactionInfo
	decodedInfo := AppleDecodedInfo{}

	if renewal, ok := payload.Data["signedRenewalInfo"].(string); ok {
		decodedInfo.RenewalInfo = decodeJWS(renewal)
	}

	if txinfo, ok := payload.Data["signedTransactionInfo"].(string); ok {
		decodedInfo.TransactionInfo = decodeJWS(txinfo)
	}

	// Save raw
	raw := map[string]interface{}{}
	_ = json.Unmarshal(decoded, &raw)
	raw["renewalInfo"] = decodedInfo.RenewalInfo
	raw["transactionInfo"] = decodedInfo.TransactionInfo

	h.store.SaveTransaction(ctx, &models.IAPTransaction{
		Platform:    "ios",
		Status:      payload.NotificationType,
		RawResponse: raw,
	})

	nType := payload.NotificationType
	sType := payload.Subtype

	// FULL ROUTING
	switch nType {
	case "DID_RENEW":
		// simple renew
		// TODO
		// get user by originalTransactionId (purchaseToken) in table iap_transactions
		h.handleDidRenew(ctx, decodedInfo)

	case "DID_CHANGE_RENEWAL_STATUS":
		switch sType {
		case "AUTO_RENEW_ENABLED":
			h.handleAutoRenewEnabled(ctx, decodedInfo)
		case "AUTO_RENEW_DISABLED":
			h.handleAutoRenewDisabled(ctx, decodedInfo)
		}

	case "DID_FAIL_TO_RENEW":
		switch sType {
		case "BILLING_RETRY":
			h.handleBillingRetry(ctx, decodedInfo)
		case "GRACE_PERIOD":
			h.handleGracePeriod(ctx, decodedInfo)
		}

	case "EXPIRED":
		switch sType {
		case "VOLUNTARY":
			h.handleExpiredVoluntary(ctx, decodedInfo)
		case "BILLING_RETRY":
			h.handleExpiredBillingRetry(ctx, decodedInfo)
		case "GRACE_PERIOD":
			h.handleExpiredGracePeriod(ctx, decodedInfo)
		}

	case "REFUND":
		h.handleRefund(ctx, decodedInfo)

	default:
		// unknown or unhandled
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "accepted"})
}

// decodeJWS extracts payload of signedRenewalInfo or signedTransactionInfo
func decodeJWS(jws string) map[string]interface{} {
	parts := strings.Split(jws, ".")
	if len(parts) != 3 {
		return nil
	}

	dec, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil
	}

	var result map[string]interface{}
	_ = json.Unmarshal(dec, &result)
	return result
}

type RTDN struct {
	Version                    string                      `json:"version,omitempty"`
	PackageName                string                      `json:"packageName,omitempty"`
	EventTimeMillis            string                      `json:"eventTimeMillis,omitempty"`
	SubscriptionNotification   *SubscriptionNotification   `json:"subscriptionNotification,omitempty"`
	OneTimeProductNotification *OneTimeProductNotification `json:"oneTimeProductNotification,omitempty"`
	TestNotification           *TestNotification           `json:"testNotification,omitempty"`
}

type SubscriptionNotification struct {
	NotificationType int    `json:"notificationType"`
	PurchaseToken    string `json:"purchaseToken"`
	SubscriptionId   string `json:"subscriptionId"`
}

type OneTimeProductNotification struct {
	NotificationType int    `json:"notificationType"`
	PurchaseToken    string `json:"purchaseToken"`
	Sku              string `json:"sku"`
}

type TestNotification struct {
	PurchaseToken string `json:"purchaseToken,omitempty"`
}

// GoogleNotification POST /iap/google/notifications
// Receives Pub/Sub push messages that contain
// Google Play Real-time Developer Notifications (RTDN).
//
// Endpoint: POST /iap/google/notifications
//
// Pub/Sub push body format:
//
//	{
//	  "message": {
//	    "data":"<base64-encoded JSON>",
//	    "attributes": { ... },
//	    "messageId": "..."
//	  },
//	  "subscription":"projects/.../subscriptions/..."
//
// / }
//
// The decoded `data` is a JSON like:
//
//	{
//	  "version":"1.0",
//	  "packageName":"com.example.app",
//	  "eventTimeMillis":"1599999999999",
//	  "subscriptionNotification": {
//	      "notificationType": 2,
//	      "purchaseToken":"token...",
//	      "subscriptionId":"sub_monthly_premium"
//	  }
//	}
//
// OR
//
//	{
//	  "oneTimeProductNotification": {
//	      "notificationType": 1,
//	      "purchaseToken":"token...",
//	      "sku":"coins_1000"
//	  }
//	}
//
// See: https://developer.android.com/google/play/billing/realtime_developer_notifications
func (h *Handler) GoogleNotification(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// Minimal Pub/Sub push envelope
	var envelope struct {
		Message struct {
			Data       string                 `json:"data"`
			Attributes map[string]interface{} `json:"attributes,omitempty"`
			MessageID  string                 `json:"messageId,omitempty"`
		} `json:"message"`
		Subscription string `json:"subscription,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&envelope); err != nil {
		http.Error(w, "invalid pubsub envelope", http.StatusBadRequest)
		return
	}

	if envelope.Message.Data == "" {
		http.Error(w, "missing data", http.StatusBadRequest)
		return
	}

	// Decode base64 payload
	payloadBytes, err := base64.StdEncoding.DecodeString(envelope.Message.Data)
	if err != nil {
		http.Error(w, "invalid base64 data", http.StatusBadRequest)
		return
	}

	// RTDN payload struct (partial; only fields we need)
	var rtdn RTDN
	if err := json.Unmarshal(payloadBytes, &rtdn); err != nil {
		http.Error(w, "invalid rtdn payload", http.StatusBadRequest)
		return
	}

	// Prepare a generic saved record for audit
	raw := map[string]interface{}{}
	_ = json.Unmarshal(payloadBytes, &raw)

	// Process subscription notification
	if rtdn.SubscriptionNotification != nil {
		notif := rtdn.SubscriptionNotification
		productId := notif.SubscriptionId
		purchaseToken := notif.PurchaseToken

		// verify with Google Play API (reuse your verifier)
		verifyRes, verr := h.verifier.VerifyGoogle(ctx, productId, purchaseToken)
		// Save transaction (idempotency checks should be added)
		tx := &models.IAPTransaction{
			Platform:      "google",
			PurchaseToken: purchaseToken,
			ProductID:     "",
			Status:        fmt.Sprintf("subscription_notification_%d", notif.NotificationType),
			RawResponse:   map[string]interface{}{"rtdn": raw, "verify": verifyRes},
		}
		if verr != nil {
			// Save error info and respond 200 (so Pub/Sub won't retry forever) or 5xx if you want retry semantics
			tx.RawResponse["verify_error"] = verr.Error()
			h.store.SaveTransaction(ctx, tx)
			// choose to ack (200) so Pub/Sub doesn't redeliver; or return 500 to let Pub/Sub retry.
			// For safety, we ack and rely on background job to re-verify (recommended).
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"status": "received", "note": "verify failed, saved for later"})
			return
		}

		// attach verified product id / other details
		// productId stored elsewhere; if your store maps storeProductId -> catalog, fill ProductID accordingly
		tx.RawResponse["verified_at"] = time.Now().UTC().Format(time.RFC3339)
		h.store.SaveTransaction(ctx, tx)

		// Route by notificationType
		switch notif.NotificationType {
		case 1: // SUBSCRIPTION_RECOVERED - A subscription was recovered from account hold or resumed from pause.
		case 2: // SUBSCRIPTION_RENEWED - An active subscription was renewed.
		case 3: // SUBSCRIPTION_CANCELED - A subscription was either voluntarily or involuntarily cancelled. For voluntary cancellation, sent when the user cancels.
		case 4: // SUBSCRIPTION_PURCHASED - A new subscription was purchased.
		case 5: // SUBSCRIPTION_ON_HOLD - A subscription has entered account hold (if enabled).
		case 6: // SUBSCRIPTION_IN_GRACE_PERIOD - A subscription has entered grace period (if enabled).
		case 7: // SUBSCRIPTION_RESTARTED - User has restored their subscription from Play > Account > Subscriptions. The subscription was canceled but had not expired yet when the user restores. For more information, see Restorations.
		case 8: // SUBSCRIPTION_PRICE_CHANGE_CONFIRMED (DEPRECATED) - A subscription price change has successfully been confirmed by the user.
		case 9: // SUBSCRIPTION_DEFERRED - A subscription's recurrence time has been extended.
		case 10: // SUBSCRIPTION_PAUSED - A subscription has been paused.
		case 11: // SUBSCRIPTION_PAUSE_SCHEDULE_CHANGED - A subscription pause schedule has been changed.
		case 12: // SUBSCRIPTION_REVOKED - A subscription has been revoked from the user before the expiration time.
		case 13: // SUBSCRIPTION_EXPIRED - A subscription has expired.
		case 19: // SUBSCRIPTION_PRICE_CHANGE_UPDATED - A subscription item's price change details are updated.
		case 20: // SUBSCRIPTION_PENDING_PURCHASE_CANCELED - A pending transaction of a subscription has been canceled.
		case 22: // SUBSCRIPTION_PRICE_STEP_UP_CONSENT_UPDATED - A subscription's consent period for price step-up has begun or the user has provided consent for the price step-up. This RTDN is sent only for subscriptions in a region where price step-up is required.
		default:
			// other types
		}

		// Acknowledge Pub/Sub
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		return
	}

	// Process one-time product notification
	if rtdn.OneTimeProductNotification != nil {
		notif := rtdn.OneTimeProductNotification
		productId := notif.Sku
		purchaseToken := notif.PurchaseToken

		verifyRes, verr := h.verifier.VerifyGoogle(ctx, productId, purchaseToken)
		tx := &models.IAPTransaction{
			Platform:      "google",
			PurchaseToken: purchaseToken,
			ProductID:     "",
			Status:        fmt.Sprintf("one_time_notification_%d", notif.NotificationType),
			RawResponse:   map[string]interface{}{"rtdn": raw, "verify": verifyRes},
		}
		if verr != nil {
			tx.RawResponse["verify_error"] = verr.Error()
			h.store.SaveTransaction(ctx, tx)
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]string{"status": "received", "note": "verify failed, saved for later"})
			return
		}
		tx.RawResponse["verified_at"] = time.Now().UTC().Format(time.RFC3339)
		h.store.SaveTransaction(ctx, tx)

		switch notif.NotificationType {
		case 1:
			// TODO
			// get user by purchaseToke in table iap_transactions
			// PURCHASED / CONSUMPTION? map codes according to google docs
		default:
			// other event types
		}

		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		return
	}

	// Unknown RTDN type (maybe testNotification)
	h.store.SaveTransaction(ctx, &models.IAPTransaction{
		Platform:    "google",
		Status:      "unknown_rtdn",
		RawResponse: raw,
	})

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "accepted"})
}
