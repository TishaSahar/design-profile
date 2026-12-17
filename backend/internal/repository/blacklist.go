package repository

import (
	"context"
	"fmt"

	"design-profile/backend/internal/model"

	"github.com/jackc/pgx/v5/pgxpool"
)

// BlacklistRepository stores the contacts that may not submit requests.
// Values must already be normalized.
type BlacklistRepository struct {
	db *pgxpool.Pool
}

func NewBlacklistRepository(db *pgxpool.Pool) *BlacklistRepository {
	return &BlacklistRepository{db: db}
}

// Add blacklists all the contacts at once; those already listed stay as they are.
func (r *BlacklistRepository) Add(ctx context.Context, contacts []model.BlacklistContact) error {
	kinds, values := splitContacts(contacts)
	_, err := r.db.Exec(ctx,
		`INSERT INTO blacklist (kind, value)
		 SELECT * FROM unnest($1::text[], $2::text[])
		 ON CONFLICT DO NOTHING`,
		kinds, values,
	)
	if err != nil {
		return fmt.Errorf("add to blacklist: %w", err)
	}
	return nil
}

// Remove takes the contacts off the blacklist; those not listed are ignored.
func (r *BlacklistRepository) Remove(ctx context.Context, contacts []model.BlacklistContact) error {
	kinds, values := splitContacts(contacts)
	_, err := r.db.Exec(ctx,
		`DELETE FROM blacklist
		 WHERE (kind, value) IN (SELECT * FROM unnest($1::text[], $2::text[]))`,
		kinds, values,
	)
	if err != nil {
		return fmt.Errorf("remove from blacklist: %w", err)
	}
	return nil
}

// Find returns those of the given contacts that are blacklisted.
func (r *BlacklistRepository) Find(ctx context.Context, contacts []model.BlacklistContact) ([]model.BlacklistContact, error) {
	kinds, values := splitContacts(contacts)
	rows, err := r.db.Query(ctx,
		`SELECT kind, value FROM blacklist
		 WHERE (kind, value) IN (SELECT * FROM unnest($1::text[], $2::text[]))`,
		kinds, values,
	)
	if err != nil {
		return nil, fmt.Errorf("find in blacklist: %w", err)
	}
	defer rows.Close()

	var found []model.BlacklistContact
	for rows.Next() {
		var c model.BlacklistContact
		if err := rows.Scan(&c.Kind, &c.Value); err != nil {
			return nil, fmt.Errorf("scan blacklist contact: %w", err)
		}
		found = append(found, c)
	}
	return found, rows.Err()
}

func splitContacts(contacts []model.BlacklistContact) (kinds, values []string) {
	kinds = make([]string, len(contacts))
	values = make([]string, len(contacts))
	for i, c := range contacts {
		kinds[i], values[i] = c.Kind, c.Value
	}
	return kinds, values
}
