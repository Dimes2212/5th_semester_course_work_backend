package admin

import "errors"

var (
	ErrReportNotFound        = errors.New("report not found")
	ErrInvalidReportAction   = errors.New("invalid report action")
	ErrReportAlreadyResolved = errors.New("report already resolved")
	ErrInvalidUserID         = errors.New("invalid user id")
	ErrUserNotFound          = errors.New("user not found")
	ErrInvalidBlockedValue   = errors.New("invalid blocked value")
	ErrInvalidListingID      = errors.New("invalid listing id")
	ErrListingNotFound       = errors.New("listing not found")
)
