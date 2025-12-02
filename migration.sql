CREATE TABLE IF NOT EXISTS iap_products (
    id serial PRIMARY KEY DEFAULT NOT NULL,
    uuid UUID NOT NULL UNIQUE,
    catalogId INTEGER NOT NULL, -- mapping table catalog
    name TEXT NOT NULL,
    price NUMERIC(12,2) NOT NULL,
    platform TEXT NOT NULL CHECK (platform IN ('google','ios')),
    storeProductId TEXT NOT NULL, -- google subscriptionId/sku , apple productID
    isActive BOOLEAN DEFAULT TRUE,
    metadata JSONB DEFAULT '{}',
    createdAt TIMESTAMP WITH TIME ZONE DEFAULT now(),
    modifiedAt TIMESTAMP WITH TIME ZONE DEFAULT now()
);

CREATE TABLE IF NOT EXISTS iap_transactions (
    id serial PRIMARY KEY DEFAULT NOT NULL,
    uuid UUID NOT NULL UNIQUE,
    userId INT NOT NULL,
    platform TEXT NOT NULL CHECK (platform IN ('google','ios')),
    purchaseToken TEXT,
    productId UUID REFERENCES iap_products(id),
    status TEXT NOT NULL,
    rawResponse JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT now(),
    modifiedAt TIMESTAMP WITH TIME ZONE DEFAULT now()
);