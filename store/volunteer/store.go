// Package volunteer stores the school's accounts, tasks, and approved hours in SQLite.
package volunteer

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"time"

	"modernc.org/sqlite"

	"github.com/usememos/memos/store"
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

var (
	// ErrConflict indicates a duplicate or stale operation.
	ErrConflict = errors.New("记录状态已改变、账号已存在或名额已满")
	// ErrForbidden indicates that the actor cannot operate on the record.
	ErrForbidden = errors.New("你没有权限执行此操作")
	// ErrInvalid indicates that the supplied values cannot be applied.
	ErrInvalid = errors.New("请检查输入内容")
)

type invalidInput string

func (e invalidInput) Error() string { return string(e) }

func (e invalidInput) Unwrap() error { return ErrInvalid }

// Store holds the school schema and shares Memos' SQLite connection.
type Store struct {
	db    *sql.DB
	users interface {
		CreateUserTx(context.Context, *sql.Tx, *store.User) (*store.User, error)
	}
}

// Actor identifies an authenticated user and their effective school role.
type Actor struct {
	ID   int32
	Name string
	Role string
}

// Open applies the school schema once, after Memos' own migrations.
func Open(ctx context.Context, base *store.Store) (*Store, error) {
	driver, ok := base.GetDriver().(interface {
		CreateUserTx(context.Context, *sql.Tx, *store.User) (*store.User, error)
	})
	if !ok {
		return nil, errors.New("the volunteer system requires SQLite")
	}
	s := &Store{db: base.GetDriver().GetDB(), users: driver}
	err := s.transact(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS school_schema (version INTEGER PRIMARY KEY)"); err != nil {
			return err
		}
		var version int
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(version), 0) FROM school_schema").Scan(&version); err != nil {
			return err
		}
		migrations := []string{schemaV1, schemaV2, schemaV3, schemaV4, schemaV5}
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
		return nil
	})
	return s, err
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
	var sqliteErr *sqlite.Error
	if errors.As(err, &sqliteErr) && (sqliteErr.Code() == 2067 || sqliteErr.Code() == 1555) {
		return ErrConflict
	}
	return err
}

// Actor resolves school roles from the server-authenticated account.
func (s *Store) Actor(ctx context.Context, user *store.User) (Actor, error) {
	a := Actor{ID: user.ID, Name: user.Nickname}
	if a.Name == "" {
		a.Name = user.Username
	}
	if user.Role == store.RoleAdmin {
		a.Role = "admin"
		return a, nil
	}
	err := s.db.QueryRowContext(ctx, "SELECT role FROM school_profile WHERE user_id=?", a.ID).Scan(&a.Role)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrForbidden
	}
	return a, err
}

// Registration contains a pending account request, with a pre-hashed password.
type Registration struct {
	ID                                               int32
	Username, Name, ClassName, Hash, VolunteerNumber string
}

// Register stores a pending application without creating a sign-in account.
func (s *Store) Register(ctx context.Context, r Registration) error {
	number, err := normalizeVolunteerNumber(r.VolunteerNumber)
	if err != nil {
		return err
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		if err := requireAvailableVolunteerNumber(ctx, tx, number, 0); err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO school_registration(username,name,class_name,password_hash,volunteer_number)
			SELECT ?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM user WHERE username=? COLLATE NOCASE)`,
			r.Username, r.Name, r.ClassName, r.Hash, number, r.Username)
		return changed(result, err)
	})
}

// CreateTeacher creates the user and its school profile atomically.
func (s *Store) CreateTeacher(ctx context.Context, who Actor, r Registration) error {
	if who.Role != "admin" {
		return ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var pending bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM school_registration WHERE username=? AND state='pending')", r.Username).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return ErrConflict
		}
		return s.createAccount(ctx, tx, r, "teacher")
	})
}

// ReviewRegistration activates a student account only after approval.
func (s *Store) ReviewRegistration(ctx context.Context, who Actor, id int32, approve bool, legacyVolunteerNumber string) error {
	if who.Role != "admin" && !(who.Role == "teacher" && approve) {
		return ErrForbidden
	}
	return s.transact(ctx, func(tx *sql.Tx) error {
		var r Registration
		err := tx.QueryRowContext(ctx, `SELECT username,name,class_name,password_hash,COALESCE(volunteer_number,'') FROM school_registration
			WHERE id=? AND state='pending'`, id).Scan(&r.Username, &r.Name, &r.ClassName, &r.Hash, &r.VolunteerNumber)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		state := "rejected"
		if approve {
			if r.VolunteerNumber == "" {
				r.VolunteerNumber, err = normalizeVolunteerNumber(legacyVolunteerNumber)
				if err != nil {
					return err
				}
			}
			if err := requireAvailableVolunteerNumber(ctx, tx, r.VolunteerNumber, id); err != nil {
				return err
			}
			if err := s.createAccount(ctx, tx, r, "student"); err != nil {
				return err
			}
			state = "approved"
		}
		_, err = tx.ExecContext(ctx, `UPDATE school_registration SET state=?, password_hash=NULL, volunteer_number=NULLIF(?,''),
			reviewed_by=?, reviewed_at=? WHERE id=?`, state, r.VolunteerNumber, who.ID, now(), id)
		return err
	})
}

func (s *Store) createAccount(ctx context.Context, tx *sql.Tx, r Registration, role string) error {
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM user WHERE username=? COLLATE NOCASE)", r.Username).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrConflict
	}
	account, err := s.users.CreateUserTx(ctx, tx, &store.User{
		Username: r.Username, Nickname: r.Name, PasswordHash: r.Hash, Role: store.RoleUser,
	})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO school_profile(user_id,role,class_name,volunteer_number) VALUES (?,?,?,NULLIF(?,''))",
		account.ID, role, r.ClassName, r.VolunteerNumber)
	return err
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return ErrConflict
	}
	return err
}
