// Package dbutils contains database helpers shared by module repositories.
package dbutils

import (
	"database/sql"
	stderrors "errors"

	"github.com/lib/pq"

	"github.com/SashaVasal/stroy_material_parser/pkg/errors"
)

// HandlePostgresError translates raw driver errors into typed application errors.
func HandlePostgresError(err error) error {
	if err == nil {
		return nil
	}
	if stderrors.Is(err, sql.ErrNoRows) {
		return errors.ErrDataNotFound
	}
	var pqErr *pq.Error
	if stderrors.As(err, &pqErr) {
		switch pqErr.Code {
		case "23505": // unique_violation
			return errors.ErrDuplicatedData
		case "23503": // foreign_key_violation
			return errors.ErrConflict
		}
	}
	return errors.NewInternalError(err)
}
