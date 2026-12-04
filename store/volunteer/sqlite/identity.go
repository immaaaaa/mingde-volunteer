package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/usememos/memos/store"
	school "github.com/usememos/memos/store/volunteer"
)

// Identity returns only roles actually granted to the account.
func (s *Store) Identity(ctx context.Context, who school.Actor) (school.Identity, error) {
	result := school.Identity{ID: who.ID, Roles: []string{}}
	var admin bool
	var profile sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT u.role='ADMIN',p.role,EXISTS(SELECT 1 FROM school_owner o WHERE o.user_id=u.id) FROM user u LEFT JOIN school_profile p ON p.user_id=u.id WHERE u.id=? AND u.row_status='NORMAL'`, who.ID).Scan(&admin, &profile, &result.Owner)
	if err != nil {
		return result, err
	}
	if admin {
		result.Roles = append(result.Roles, "admin")
	}
	if profile.Valid {
		result.Roles = append(result.Roles, profile.String)
	}
	return result, nil
}

// SwitchRole selects a granted identity without changing account privileges.
func (s *Store) SwitchRole(ctx context.Context, who school.Actor, role string) error {
	identity, err := s.Identity(ctx, who)
	if err != nil {
		return err
	}
	if slices.Contains(identity.Roles, role) {
		_, err = s.db.ExecContext(ctx, `INSERT INTO school_active_role VALUES (?,?) ON CONFLICT(user_id) DO UPDATE SET role=excluded.role`, who.ID, role)
		return err
	}
	return school.ErrForbidden
}

// ChangeRole adjusts a secondary role, or lets the original administrator revoke administration.
func (s *Store) ChangeRole(ctx context.Context, who school.Actor, id int32, role string) error {
	if who.Role != "admin" {
		return school.ErrForbidden
	}
	if role != "teacher" && role != "student" && role != "revoke-admin" {
		return school.ErrInvalid
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var root int32
		if err := tx.QueryRowContext(ctx, `SELECT user_id FROM school_owner WHERE singleton=1`).Scan(&root); err != nil {
			return err
		}
		if id == root && id != who.ID {
			return school.ErrForbidden
		}
		var targetRole string
		if err := tx.QueryRowContext(ctx, `SELECT role FROM user WHERE id=? AND row_status='NORMAL'`, id).Scan(&targetRole); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return school.ErrForbidden
			}
			return err
		}
		if role == "revoke-admin" {
			if who.ID != root || id == root || targetRole != "ADMIN" {
				return school.ErrForbidden
			}
			if _, err := s.users.UpdateUserTx(ctx, tx, &store.UpdateUser{ID: id, Role: new(store.RoleUser)}); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO school_profile(user_id,role) VALUES (?,'teacher')`, id); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `INSERT INTO school_profile(user_id,role) VALUES (?,?) ON CONFLICT(user_id) DO UPDATE SET role=excluded.role`, id, role); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM school_active_role WHERE user_id=?`, id)
		return err
	})
}
