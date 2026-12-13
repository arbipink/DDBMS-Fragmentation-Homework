package repository

import (
	"crypto/rand"
	"fmt"
	"math"

	"ticketing-api/internal/model"

	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) CreateBooking(request model.CreateBookingRequest) (model.Booking, error) {
	booking := model.Booking{
		CustomerID: request.CustomerID,
		Status:     "pending",
	}
	bookingID, err := newUUID()
	if err != nil {
		return model.Booking{}, err
	}
	booking.BookingID = bookingID

	paymentID, err := newUUID()
	if err != nil {
		return model.Booking{}, err
	}

	err = r.db.Transaction(func(tx *gorm.DB) error {
		items := make([]model.BookingItem, 0, len(request.Items))
		var totalCents int64
		for _, input := range request.Items {
			var ticketType model.TicketType
			if err := tx.First(&ticketType, "ticket_type_id = ?", input.TicketTypeID).Error; err != nil {
				return err
			}

			unitPriceCents := int64(math.Round(ticketType.Price * 100))
			totalCents += unitPriceCents * int64(input.Quantity)
			items = append(items, model.BookingItem{
				CustomerID:   request.CustomerID,
				BookingID:    booking.BookingID,
				TicketTypeID: input.TicketTypeID,
				Quantity:     input.Quantity,
				UnitPrice:    float64(unitPriceCents) / 100,
			})
		}

		if err := tx.Create(&booking).Error; err != nil {
			return err
		}
		for _, item := range items {
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		}

		payment := model.Payment{
			CustomerID: request.CustomerID,
			PaymentID:  paymentID,
			BookingID:  booking.BookingID,
			Amount:     float64(totalCents) / 100,
			Status:     "pending",
		}
		return tx.Create(&payment).Error
	})
	return booking, err
}

func newUUID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", fmt.Errorf("generate UUID: %w", err)
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		value[0:4], value[4:6], value[6:8], value[8:10], value[10:16]), nil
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
