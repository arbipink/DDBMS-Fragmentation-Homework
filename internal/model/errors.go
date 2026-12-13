package model

import "errors"

var (
	ErrBookingNotFound        = errors.New("booking not found")
	ErrBookingNotTransferable = errors.New("booking is not transferable")
	ErrBookingChanged         = errors.New("booking changed during transfer")
	ErrTransferNeedsRecovery  = errors.New("transfer compensation failed; manual reconciliation required")
)
