package service

import (
	"errors"

	"ticketing-api/internal/model"
)

type repository interface {
	CreateBooking(request model.CreateBookingRequest) (model.Booking, error)
	CustomersOnDifferentShards(sourceCustomerID, targetCustomerID string) (bool, error)
	GetBookingTransferSnapshot(customerID, bookingID string) (model.BookingTransferSnapshot, error)
	StageBookingTransfer(targetCustomerID string, snapshot model.BookingTransferSnapshot) error
	CancelSourceBooking(customerID, bookingID, expectedStatus string) error
	FinalizeBookingTransfer(targetCustomerID string, snapshot model.BookingTransferSnapshot) error
	RestoreSourceBooking(customerID, bookingID, originalStatus string) error
	DeleteBookingTransfer(targetCustomerID, bookingID string) error
	ListBookingsByCustomer(customerID string) ([]model.Booking, error)
	GetBookingSummary() (model.BookingSummary, error)
	ListEvents() ([]model.Event, error)
	ListTicketTypes(eventID string) ([]model.TicketType, error)
}

var ErrTransferNeedsRecovery = model.ErrTransferNeedsRecovery

type Service struct {
	repository repository
}

func New(repository repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) CreateBooking(request model.CreateBookingRequest) (model.Booking, error) {
	return s.repository.CreateBooking(request)
}

func (s *Service) TransferBooking(request model.TransferBookingRequest) (model.BookingTransferResult, error) {
	differentShards, err := s.repository.CustomersOnDifferentShards(request.SourceCustomerID, request.TargetCustomerID)
	if err != nil {
		return model.BookingTransferResult{}, err
	}
	if !differentShards {
		return model.BookingTransferResult{}, model.ErrCustomersOnSameShard
	}

	snapshot, err := s.repository.GetBookingTransferSnapshot(request.SourceCustomerID, request.BookingID)
	if err != nil {
		return model.BookingTransferResult{}, err
	}

	if err := s.repository.StageBookingTransfer(request.TargetCustomerID, snapshot); err != nil {
		return model.BookingTransferResult{}, err
	}

	if err := s.repository.CancelSourceBooking(request.SourceCustomerID, request.BookingID, snapshot.Booking.Status); err != nil {
		deleteErr := s.repository.DeleteBookingTransfer(request.TargetCustomerID, request.BookingID)
		restoreErr := s.repository.RestoreSourceBooking(request.SourceCustomerID, request.BookingID, snapshot.Booking.Status)
		if deleteErr != nil || restoreErr != nil {
			return model.BookingTransferResult{}, errors.Join(ErrTransferNeedsRecovery, err, deleteErr, restoreErr)
		}
		return model.BookingTransferResult{}, err
	}

	if err := s.repository.FinalizeBookingTransfer(request.TargetCustomerID, snapshot); err != nil {
		deleteErr := s.repository.DeleteBookingTransfer(request.TargetCustomerID, request.BookingID)
		if deleteErr != nil {
			return model.BookingTransferResult{}, errors.Join(ErrTransferNeedsRecovery, err, deleteErr)
		}
		restoreErr := s.repository.RestoreSourceBooking(request.SourceCustomerID, request.BookingID, snapshot.Booking.Status)
		if restoreErr != nil {
			return model.BookingTransferResult{}, errors.Join(ErrTransferNeedsRecovery, err, restoreErr)
		}
		return model.BookingTransferResult{}, err
	}

	return model.BookingTransferResult{
		SourceCustomerID: request.SourceCustomerID,
		TargetCustomerID: request.TargetCustomerID,
		BookingID:        request.BookingID,
		Status:           snapshot.Booking.Status,
	}, nil
}

func (s *Service) ListBookingsByCustomer(customerID string) ([]model.Booking, error) {
	return s.repository.ListBookingsByCustomer(customerID)
}

func (s *Service) GetBookingSummary() (model.BookingSummary, error) {
	return s.repository.GetBookingSummary()
}

func (s *Service) ListEvents() ([]model.Event, error) {
	return s.repository.ListEvents()
}

func (s *Service) ListTicketTypes(eventID string) ([]model.TicketType, error) {
	return s.repository.ListTicketTypes(eventID)
}
