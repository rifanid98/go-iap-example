package models

import "time"

type IAPProduct struct {
	ID             string                 `db:"id" json:"id"`
	CatalogID      int                    `db:"catalogId" json:"catalogId"`
	Name           string                 `db:"name" json:"name"`
	Price          float64                `db:"price" json:"price"`
	Platform       string                 `db:"platform" json:"platform"`
	StoreProductID string                 `db:"storeProductId" json:"storeProductId"`
	IsActive       bool                   `db:"isActive" json:"isActive"`
	Metadata       map[string]interface{} `db:"metadata" json:"metadata"`
	CreatedAt      *time.Time             `db:"createdAt" json:"createdAt"`
	UpdatedAt      *time.Time             `db:"modifiedAt" json:"modifiedAt"`
}

type IAPTransaction struct {
	ID            string                 `db:"id" json:"id"`
	UserID        int64                  `db:"userId" json:"userId"`
	Platform      string                 `db:"platform" json:"platform"`
	PurchaseToken string                 `db:"purchaseToken" json:"purchaseToken"`
	ProductID     string                 `db:"productId" json:"productId"`
	Status        string                 `db:"status" json:"status"`
	RawResponse   map[string]interface{} `db:"rawResponse" json:"rawResponse"`
	CreatedAt     *time.Time             `db:"createdAt" json:"createdAt"`
	UpdatedAt     *time.Time             `db:"modifiedAt" json:"modifiedAt"`
}
