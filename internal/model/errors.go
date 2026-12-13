package model

import "errors"

var (
	ErrBookingNotFound        = errors.New("booking not found")
	ErrBookingNotTransferable = errors.New("booking is not transferable")
	ErrBookingChanged         = errors.New("booking changed during transfer")
	ErrCustomersOnSameShard   = errors.New("source and target customers map to the same shard")
	ErrTransferNeedsRecovery  = errors.New("transfer compensation failed; manual reconciliation required")
)
