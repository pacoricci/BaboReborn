package administration

import (
	"errors"
	"net/http"

	"baboreborn/backend/server/access"
	"baboreborn/backend/server/hosting"
)

// Error text is the public API code; status classification uses identity, not text.
var (
	errOperationPending   = errors.New("room_operation_pending")
	errStorageUnavailable = errors.New("storage_unavailable")
	errStorageRead        = errors.New("storage_read_failed")
	errStorageWrite       = errors.New("storage_write_failed")
	errStorageCommit      = errors.New("storage_commit_failed")
)

func errorStatus(err error) int {
	var configError hosting.ConfigError
	switch {
	case errors.As(err, &configError):
		return http.StatusBadRequest
	case errors.Is(err, errOperationPending):
		return http.StatusConflict
	case errors.Is(err, errStorageUnavailable), errors.Is(err, errStorageRead),
		errors.Is(err, errStorageWrite), errors.Is(err, errStorageCommit),
		errors.Is(err, access.ErrCentralUnavailable), errors.Is(err, access.ErrInvalidAccountResponse):
		return http.StatusServiceUnavailable
	default:
		return http.StatusForbidden
	}
}
