// Package sqlite stores the school's accounts, tasks, and approved hours in SQLite.
package sqlite

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"time"

	modernsqlite "modernc.org/sqlite"

	"github.com/usememos/memos/store"
	memosqlite "github.com/usememos/memos/store/db/sqlite"
	school "github.com/usememos/memos/store/volunteer"
)

//go:embed 001.sql
var schemaV1 string

//go:embed 002.sql
var schemaV2 string

//go:embed 003.sql
var schemaV3 string

//go:embed 004.sql
var schemaV4 string

//go:embed 005.sql
var schemaV5 string

//go:embed 006.sql
var schemaV6 string

//go:embed 007.sql
var schemaV7 string

//go:embed 008.sql
var schemaV8 string

//go:embed 009.sql
var schemaV9 string

//go:embed 010.sql
var schemaV10 string

//go:embed 011.sql
var schemaV11 string

//go:embed 012.sql
var schemaV12 string

//go:embed 013.sql
var schemaV13 string

//go:embed 014.sql
var schemaV14 string

//go:embed 015.sql
var schemaV15 string

//go:embed 016.sql
var schemaV16 string

//go:embed 017.sql
var schemaV17 string

//go:embed 018.sql
var schemaV18 string

//go:embed 019.sql
var schemaV19 string

//go:embed 020.sql
var schemaV20 string

//go:embed 021.sql
var schemaV21 string

var _ school.Repository = (*Store)(nil)

// Store holds the school schema and shares Memos' SQLite connection.
type Store struct {
	db    *sql.DB
	users interface {
		CreateUserTx(context.Context, *sql.Tx, *store.User) (*store.User, error)
		UpdateUserTx(context.Context, *sql.Tx, *store.UpdateUser) (*store.User, error)
	}
}

// Open applies the school schema once, after Memos' own migrations.
func Open(ctx context.Context, base *store.Store) (*Store, error) {
	driver, ok := base.GetDriver().(*memosqlite.DB)
	if !ok {
		return nil, errors.New("the volunteer system requires SQLite")
	}
	s := &Store{db: driver.GetDB(), users: driver}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS school_schema (version INTEGER PRIMARY KEY)"); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM school_schema").Scan(&version); err != nil {
			return err
		}
		migrations := schoolMigrations()
		if version < 0 || version > len(migrations) {
			return errors.New("unsupported school schema version")
		}
		for i := version; i < len(migrations); i++ {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO school_schema VALUES (?)", i+1); err != nil {
				return err
			}
		}
		if version < 11 {
			rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
			if err != nil {
				return err
			}
			defer rows.Close()
			invalid := rows.Next()
			rowErr := rows.Err()
			if err := rows.Close(); err != nil {
				return err
			}
			if rowErr != nil {
				return rowErr
			}
			if invalid {
				return errors.New("school migration contains invalid foreign key references")
			}
			// The replacement table now contains the same primary keys. Clear the
			// deferred DROP bookkeeping only after checking the final schema.
			if _, err := tx.ExecContext(ctx, "PRAGMA defer_foreign_keys=OFF"); err != nil {
				return err
			}
		}
		return nil
	})
	return s, err
}

func schoolMigrations() []string {
	return []string{schemaV1, schemaV2, schemaV3, schemaV4, schemaV5, schemaV6, schemaV7, schemaV8, schemaV9, schemaV10, schemaV11, schemaV12, schemaV13, schemaV14, schemaV15, schemaV16, schemaV17, schemaV18, schemaV19, schemaV20, schemaV21}
}

func (s *Store) transact(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err == nil {
		err = tx.Commit()
	}
	var sqliteErr *modernsqlite.Error
	if errors.As(err, &sqliteErr) && (sqliteErr.Code() == 2067 || sqliteErr.Code() == 1555) {
		return school.ErrConflict
	}
	return err
}

// Actor resolves school roles from the server-authenticated account.
func (s *Store) Actor(ctx context.Context, user school.Account) (school.Actor, error) {
	a := school.Actor{ID: user.ID, Name: user.DisplayName}
	if a.Name == "" {
		a.Name = user.Username
	}
	if user.Admin {
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO school_owner SELECT 1,id FROM user WHERE role='ADMIN' ORDER BY id LIMIT 1`); err != nil {
			return a, err
		}
		var selected string
		err := s.db.QueryRowContext(ctx, `SELECT a.role FROM school_active_role a JOIN school_profile p ON p.user_id=a.user_id WHERE a.user_id=? AND a.role=p.role`, a.ID).Scan(&selected)
		if err == nil {
			a.Role = selected
			return a, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return a, err
		}
		a.Role = "admin"
		return a, nil
	}
	err := s.db.QueryRowContext(ctx, "SELECT role FROM school_profile WHERE user_id=?", a.ID).Scan(&a.Role)
	if errors.Is(err, sql.ErrNoRows) {
		err = school.ErrForbidden
	}
	return a, err
}

// Register submits a student registration under the current approval policy.
func (s *Store) Register(ctx context.Context, r school.Registration) error {
	_, err := s.RegisterStudent(ctx, r)
	return err
}

// RegisterStudent atomically submits a registration and applies the active approval window.
func (s *Store) RegisterStudent(ctx context.Context, r school.Registration) (bool, error) {
	number, err := school.NormalizeVolunteerNumber(r.VolunteerNumber)
	if err != nil {
		return false, err
	}
	phone, err := school.NormalizePhone(r.Phone)
	if err != nil {
		return false, err
	}
	r.VolunteerNumber, r.Phone = number, phone
	automatic := false
	err = s.transact(ctx, func(tx *sql.Tx) error {
		if err := registrationNumberAvailable(ctx, tx, r.Username, number, r.Name, 0); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO school_registration(username,name,class_name,password_hash,volunteer_number,phone)
			SELECT ?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM user WHERE username=? COLLATE NOCASE)`,
			r.Username, r.Name, r.ClassName, r.Hash, number, phone, r.Username)
		if err := changed(result, err); err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		var expires string
		var enabledBy sql.NullInt64
		err = tx.QueryRowContext(ctx, "SELECT expires_at,enabled_by FROM school_registration_window WHERE id=1").Scan(&expires, &enabledBy)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		deadline, err := time.Parse(time.RFC3339Nano, expires)
		if err != nil {
			return err
		}
		if !time.Now().Before(deadline) {
			return nil
		}
		if err := s.approveStudent(ctx, tx, r); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE school_registration SET state='approved',password_hash=NULL,reviewed_by=?,reviewed_at=? WHERE id=?", enabledBy, now(), id)
		automatic = err == nil
		return err
	})
	if err != nil {
		return false, err
	}
	return automatic, nil
}

// CreateTeacher creates the user and its school profile atomically.
func (s *Store) CreateTeacher(ctx context.Context, who school.Actor, r school.Registration) error {
	if who.Role != "admin" {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var pending bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_registration WHERE username=? AND state='pending')", r.Username).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return school.ErrConflict
		}
		return s.createAccount(ctx, tx, r, "teacher")
	})
}

// ReviewRegistration activates a student account only after approval.
func (s *Store) ReviewRegistration(ctx context.Context, who school.Actor, id int32, approve bool, legacyVolunteerNumber string) error {
	if who.Role != "admin" && (who.Role != "teacher" || !approve) {
		return school.ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var r school.Registration
		err := tx.QueryRowContext(ctx, `SELECT username,name,class_name,password_hash,COALESCE(volunteer_number,''),COALESCE(phone,'') FROM school_registration
			WHERE id=? AND state='pending'`, id).Scan(&r.Username, &r.Name, &r.ClassName, &r.Hash, &r.VolunteerNumber, &r.Phone)
		if errors.Is(err, sql.ErrNoRows) {
			return school.ErrConflict
		}
		if err != nil {
			return err
		}
		state := "rejected"
		if approve {
			if r.VolunteerNumber == "" {
				r.VolunteerNumber, err = school.NormalizeVolunteerNumber(legacyVolunteerNumber)
				if err != nil {
					return err
				}
			}
			if err := registrationNumberAvailable(ctx, tx, r.Username, r.VolunteerNumber, r.Name, id); err != nil {
				return err
			}
			if err := s.approveStudent(ctx, tx, r); err != nil {
				return err
			}
			state = "approved"
		}
		_, err = tx.ExecContext(ctx, `UPDATE school_registration SET state=?, password_hash=NULL, volunteer_number=NULLIF(?,''),
			reviewed_by=?, reviewed_at=? WHERE id=?`, state, r.VolunteerNumber, who.ID, now(), id)
		return err
	})
}

func (s *Store) createAccount(ctx context.Context, tx *sql.Tx, r school.Registration, role string) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user WHERE username=? COLLATE NOCASE)", r.Username).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return school.ErrConflict
	}
	account, err := s.users.CreateUserTx(ctx, tx, &store.User{
		Username: r.Username, Nickname: r.Name, PasswordHash: r.Hash, Role: store.RoleUser,
	})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO school_profile(user_id,role,class_name,volunteer_number,phone) VALUES (?,?,?,NULLIF(?,''),NULLIF(?,''))",
		account.ID, role, r.ClassName, r.VolunteerNumber, r.Phone)
	return err
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return school.ErrConflict
	}
	return err
}
