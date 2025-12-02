package store

import (
	"context"

	"github.com/example/iap-backend/internal/models"
	"github.com/jmoiron/sqlx"
)

type Store struct {
	db *sqlx.DB
}

func New(db *sqlx.DB) *Store { return &Store{db: db} }

func (s *Store) CreateProduct(ctx context.Context, p *models.IAPProduct) error {
	query := `INSERT INTO iap_products (id, "catalogId", name, price, platform, storeProductId, "isActive", metadata)
	VALUES (gen_random_uuid(), $1,$2,$3,$4,$5,$6, $7) RETURNING id, createdAt, modifiedAt` // simplified
	row := s.db.QueryRowContext(ctx, query, p.CatalogID, p.Name, p.Price, p.Platform, p.StoreProductID, p.IsActive, p.Metadata)
	var id string
	if err := row.Scan(&id, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return err
	}
	p.ID = id
	return nil
}

func (s *Store) ListProducts(ctx context.Context) ([]models.IAPProduct, error) {
	var res []models.IAPProduct
	err := s.db.SelectContext(ctx, &res, `SELECT * FROM iap_products WHERE "isActive" = true`)
	return res, err
}

func (s *Store) UpdateProduct(ctx context.Context, id string, p *models.IAPProduct) error {
	_, err := s.db.ExecContext(ctx, `UPDATE iap_products SET "catalogId"=$1, name=$2, price=$3, platform=$4, "storeProductId"=$5, "isActive"=$6, metadata=$7, "modifiedAt" = now() WHERE id=$8`, p.CatalogID, p.Name, p.Price, p.Platform, p.StoreProductID, p.IsActive, p.Metadata, id)
	return err
}

func (s *Store) SoftDeleteProduct(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE iap_products SET isActive=false, modifiedAt = now() WHERE id=$1`, id)
	return err
}

func (s *Store) SaveTransaction(ctx context.Context, t *models.IAPTransaction) error {
	_, err := s.db.NamedExecContext(ctx, `INSERT INTO iap_transactions (id, "userId", platform, "purchaseToken", "productId", status, "rawResponse") VALUES (gen_random_uuid(), :userId, :platform, :purchaseToken, :productId, :status, :rawResponse)`, t)
	return err
}
