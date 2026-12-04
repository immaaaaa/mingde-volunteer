package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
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
		CASE WHEN u.role='ADMIN' THEN 'admin' ELSE p.role END,EXISTS(SELECT 1 FROM school_owner o WHERE o.user_id=u.id),EXISTS(SELECT 1 FROM school_owner o WHERE o.user_id=? AND u.role='ADMIN' AND o.user_id<>u.id)
		FROM user u LEFT JOIN school_profile p ON p.user_id=u.id
		WHERE u.row_status='NORMAL' AND (u.role='ADMIN' OR p.user_id IS NOT NULL) ORDER BY u.username,u.id`, actor.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	accounts := make([]school.ManagedAccount, 0)
	for rows.Next() {
		var account school.ManagedAccount
		if err := rows.Scan(&account.ID, &account.Username, &account.Name, &account.Role, &account.Owner, &account.CanDemote); err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

// ResetPassword replaces another active account's hash while protecting the original administrator.
func (s *Store) ResetPassword(ctx context.Context, actor school.Actor, id int32, hash string) error {
	if actor.Role != "admin" || actor.ID == id {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var allowed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM user u WHERE u.id=? AND u.row_status='NORMAL' AND NOT EXISTS(SELECT 1 FROM school_owner o WHERE o.user_id=u.id))`, id).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return school.ErrForbidden
		}
		_, err := s.users.UpdateUserTx(ctx, tx, &store.UpdateUser{ID: id, PasswordHash: new(hash), UpdatedTs: new(time.Now().Unix())})
		return err
	})
}

// ManageAccount promotes an account or removes its login identity while retaining business history.
func (s *Store) ManageAccount(ctx context.Context, actor school.Actor, id int32, promote bool) error {
	if actor.Role != "admin" || actor.ID == id {
		return school.ErrForbidden
	}
	if id <= 0 {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var root int32
		if err := tx.QueryRowContext(ctx, "SELECT user_id FROM school_owner WHERE singleton=1").Scan(&root); err != nil {
			return err
		}
		if id == root {
			return school.ErrForbidden
		}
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
			if _, err := tx.ExecContext(ctx, `INSERT INTO school_deleted_account(user_id,username,volunteer_number) SELECT u.id,u.username,p.volunteer_number FROM user u LEFT JOIN school_profile p ON p.user_id=u.id WHERE u.id=?`, id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM school_historical_student WHERE user_id=?", id); err != nil {
				return err
			}
			update.RowStatus = new(store.Archived)
			update.Username = new("deleted-" + strconv.Itoa(int(id)) + "-" + strconv.FormatInt(time.Now().UnixNano(), 10))
			update.PasswordHash = new("")
			if _, err := tx.ExecContext(ctx, "UPDATE school_profile SET volunteer_number=NULL WHERE user_id=?", id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM school_active_role WHERE user_id=?", id); err != nil {
				return err
			}
		}
		_, err = s.users.UpdateUserTx(ctx, tx, update)
		if errors.Is(err, store.ErrLastInstanceAdmin) {
			return school.ErrForbidden
		}
		return err
	})
}
