package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

// ManagedAccounts lists enabled school accounts.
func (s *Store) ManagedAccounts(ctx context.Context, actor school.Actor) ([]school.ManagedAccount, error) {
	if actor.Role != "admin" {
		return nil, school.ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, `SELECT u.id,u.username,COALESCE(NULLIF(u.nickname,''),u.username),
		CASE WHEN u.role='ADMIN' THEN 'admin' ELSE p.role END
		FROM user u LEFT JOIN school_profile p ON p.user_id=u.id
		WHERE u.row_status='NORMAL' AND (u.role='ADMIN' OR p.user_id IS NOT NULL) ORDER BY u.username,u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := make([]school.ManagedAccount, 0)
	for rows.Next() {
		var account school.ManagedAccount
		if err := rows.Scan(&account.ID, &account.Username, &account.Name, &account.Role); err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

// ManageAccount promotes an enabled school account or archives it while retaining its history.
func (s *Store) ManageAccount(ctx context.Context, actor school.Actor, id int32, promote bool) error {
	if actor.Role != "admin" || actor.ID == id {
		return school.ErrForbidden
	}
	if id <= 0 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var role store.Role
		err := tx.QueryRowContext(ctx, `SELECT target.role FROM user target WHERE target.id=? AND target.row_status='NORMAL'
			AND (target.role='ADMIN' OR EXISTS (SELECT 1 FROM school_profile WHERE user_id=target.id))
			AND EXISTS (SELECT 1 FROM user WHERE id=? AND role='ADMIN' AND row_status='NORMAL')`, id, actor.ID).Scan(&role)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrForbidden
		}
		if err != nil {
			return err
		}
		update := &store.UpdateUser{ID: id, UpdatedTs: new(time.Now().Unix())}
		if promote {
			if role == store.RoleAdmin {
				return nil
			}
			update.Role = new(store.RoleAdmin)
		} else {
			update.RowStatus = new(store.Archived)
		}
		_, err = s.users.UpdateUserTx(ctx, tx, update)
		if errors.Is(err, store.ErrLastInstanceAdmin) {
			return school.ErrForbidden
		}
		return err
	})
}
