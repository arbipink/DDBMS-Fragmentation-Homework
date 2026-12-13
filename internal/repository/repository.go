package repository

import (
	"ticketing-api/internal/model"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) ListBookingsByCustomer(customerID string) ([]model.Booking, error) {
	var bookings []model.Booking
	err := r.db.Where("customer_id = ?", customerID).
		Order("created_at DESC").Find(&bookings).Error
	return bookings, err
}

func (r *Repository) GetBookingSummary() (model.BookingSummary, error) {
	var summary model.BookingSummary
	err := r.db.Model(&model.Booking{}).Select(`
		COUNT(*) AS total,
		COUNT(*) FILTER (WHERE status = 'paid') AS paid,
		COUNT(*) FILTER (WHERE status = 'pending') AS pending,
		COUNT(*) FILTER (WHERE status = 'cancelled') AS cancelled
	`).Scan(&summary).Error
	return summary, err
}

func (r *Repository) ListEvents() ([]model.Event, error) {
	var events []model.Event
	err := r.db.Order("starts_at").Find(&events).Error
	return events, err
}

func (r *Repository) ListTicketTypes(eventID string) ([]model.TicketType, error) {
	var ticketTypes []model.TicketType
	query := r.db.Order("name")
	if eventID != "" {
		query = query.Where("event_id = ?", eventID)
	}
	err := query.Find(&ticketTypes).Error
	return ticketTypes, err
}
