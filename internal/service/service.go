package service

import (
	"ticketing-api/internal/model"
	"ticketing-api/internal/repository"
)

type Service struct {
	repository *repository.Repository
}

func New(repository *repository.Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) CreateBooking(request model.CreateBookingRequest) (model.Booking, error) {
	return s.repository.CreateBooking(request)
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
