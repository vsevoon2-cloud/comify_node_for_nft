package server

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	// Keep this migration idempotent: local/dev environments are frequently re-created.
	stmts := []string{
		`
		CREATE TABLE IF NOT EXISTS assets (
			id UUID PRIMARY KEY,
			prompt TEXT NOT NULL,
			content_uri TEXT NOT NULL,
			source_type TEXT NOT NULL,
			provider TEXT NOT NULL,
			model TEXT NOT NULL,
			status TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		`,
		`
		CREATE TABLE IF NOT EXISTS tags (
			id UUID PRIMARY KEY,
			asset_id UUID NOT NULL REFERENCES assets(id),
			value TEXT NOT NULL,
			confidence DOUBLE PRECISION,
			source TEXT NOT NULL
		);
		`,
		`
		CREATE TABLE IF NOT EXISTS annotations (
			id UUID PRIMARY KEY,
			asset_id UUID NOT NULL REFERENCES assets(id),
			type TEXT NOT NULL,
			text TEXT NOT NULL,
			created_by TEXT NOT NULL,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		`,
		`CREATE INDEX IF NOT EXISTS tags_asset_id_idx ON tags(asset_id);`,
		`CREATE INDEX IF NOT EXISTS annotations_asset_id_idx ON annotations(asset_id);`,

		// v3.2.1: QC + provenance + artifacts
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS qc_status TEXT NOT NULL DEFAULT 'pending';`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS qc_by TEXT;`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS qc_at TIMESTAMPTZ;`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS provenance_hash TEXT;`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS provenance_uri TEXT;`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS final_latent_uri TEXT;`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS step_latents_prefix_uri TEXT;`,
		`ALTER TABLE assets ADD COLUMN IF NOT EXISTS workflow_uri TEXT;`,

		// v3.2.1: ingest idempotency receipts (unique by (task_id, asset_id, kind))
		`
		CREATE TABLE IF NOT EXISTS ingest_receipts (
			id UUID PRIMARY KEY,
			task_id TEXT NOT NULL,
			asset_id UUID NOT NULL REFERENCES assets(id),
			kind TEXT NOT NULL,
			status TEXT NOT NULL,
			object_uri TEXT,
			provenance_hash TEXT,
			error_message TEXT,
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			UNIQUE(task_id, asset_id, kind)
		);
		`,
		`CREATE INDEX IF NOT EXISTS ingest_receipts_asset_id_idx ON ingest_receipts(asset_id);`,

		// v3.2.1: mint state persistence (one record per asset for MVP).
		`
		CREATE TABLE IF NOT EXISTS mint_records (
			asset_id UUID PRIMARY KEY REFERENCES assets(id),
			chain_id INTEGER NOT NULL,
			contract TEXT NOT NULL,
			tx_hash TEXT NOT NULL,
			token_id TEXT NOT NULL,
			token_uri TEXT NOT NULL,
			provenance_cid TEXT NOT NULL,
			metadata_cid TEXT NOT NULL,
			minted_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
		`,
	}

	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			return err
		}
	}
	return nil
}
