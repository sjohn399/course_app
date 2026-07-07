package db

import (
	"database/sql"
)

// GetProfileOptions loads the profile page data: the user's metadata, their
// current subscription level, and the tiers they can subscribe to.
func GetProfileOptions(tx *sql.Tx, userId int) (ProfileOptions, error) {
	po := ProfileOptions{}

	query := `
		SELECT u.id, u.email, u.first_name, u.last_name, r.name, sl.level_name
		FROM users u
		LEFT JOIN roles r ON r.id = u.role_id
		LEFT JOIN subscription_levels sl ON sl.id = u.subscription_level_id
		WHERE u.id = ?
	`

	err := tx.QueryRowContext(BG_CONTEXT, query, userId).
		Scan(&po.User.Id, &po.User.Email, &po.User.FirstName, &po.User.LastName, &po.User.Role, &po.SubscriptionLevel)

	if err != nil {
		return ProfileOptions{}, err
	}

	tiers, err := GetSubscribableTiersQuery(tx)

	if err != nil {
		return ProfileOptions{}, err
	}

	po.Tiers = tiers

	return po, nil
}

// GetSubscribableTiersQuery returns the paid subscription tiers (those with a
// Stripe product id), cheapest first.
func GetSubscribableTiersQuery(tx *sql.Tx) ([]SubscriptionLevel, error) {
	query := `
		SELECT level_name, stripe_id, monthly_coin_amt
		FROM subscription_levels
		WHERE stripe_id != ''
		ORDER BY monthly_coin_amt
	`

	rows, err := tx.QueryContext(BG_CONTEXT, query)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	tiers := make([]SubscriptionLevel, 0)

	for rows.Next() {
		l := SubscriptionLevel{}

		if err := rows.Scan(&l.LevelName, &l.StripeId, &l.MonthlyCoinAmt); err != nil {
			return nil, err
		}

		tiers = append(tiers, l)
	}

	return tiers, nil
}

// GetSubscriptionLevelByNameQuery looks up a tier by its level name, used to
// resolve the Stripe product id a Subscribe request should check out.
func GetSubscriptionLevelByNameQuery(tx *sql.Tx, name string) (SubscriptionLevel, error) {
	query := `SELECT level_name, stripe_id, monthly_coin_amt FROM subscription_levels WHERE level_name = ?`

	l := SubscriptionLevel{}
	err := tx.QueryRowContext(BG_CONTEXT, query, name).Scan(&l.LevelName, &l.StripeId, &l.MonthlyCoinAmt)

	if err == sql.ErrNoRows {
		return SubscriptionLevel{}, nil
	} else if err != nil {
		return SubscriptionLevel{}, err
	}

	return l, nil
}
