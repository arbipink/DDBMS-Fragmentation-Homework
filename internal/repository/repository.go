package repository

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math"

	"ticketing-api/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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

func (r *Repository) CustomersOnDifferentShards(sourceCustomerID, targetCustomerID string) (bool, error) {
	var sourceShardID, targetShardID int64
	row := r.db.Raw(`
		SELECT
			get_shard_id_for_distribution_column('bookings', ?::uuid),
			get_shard_id_for_distribution_column('bookings', ?::uuid)
	`, sourceCustomerID, targetCustomerID).Row()
	if err := row.Scan(&sourceShardID, &targetShardID); err != nil {
		return false, err
	}
	return sourceShardID != targetShardID, nil
}

func (r *Repository) GetBookingTransferSnapshot(customerID, bookingID string) (model.BookingTransferSnapshot, error) {
	var snapshot model.BookingTransferSnapshot
	err := r.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("customer_id = ? AND booking_id = ?", customerID, bookingID).
			First(&snapshot.Booking).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ErrBookingNotFound
		}
		if err != nil {
			return err
		}
		if snapshot.Booking.Status == "cancelled" {
			return model.ErrBookingNotTransferable
		}
		if err := tx.Where("customer_id = ? AND booking_id = ?", customerID, bookingID).
			Find(&snapshot.Items).Error; err != nil {
			return err
		}
		return tx.Where("customer_id = ? AND booking_id = ?", customerID, bookingID).
			Find(&snapshot.Payments).Error
	})
	return snapshot, err
}

func (r *Repository) StageBookingTransfer(targetCustomerID string, snapshot model.BookingTransferSnapshot) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		booking := snapshot.Booking
		booking.CustomerID = targetCustomerID
		booking.Status = "cancelled"
		if err := tx.Create(&booking).Error; err != nil {
			return err
		}
		for _, item := range snapshot.Items {
			item.CustomerID = targetCustomerID
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) CancelSourceBooking(customerID, bookingID, expectedStatus string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Booking{}).
			Where("customer_id = ? AND booking_id = ? AND status = ?", customerID, bookingID, expectedStatus).
			Update("status", "cancelled")
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return model.ErrBookingChanged
		}
		return nil
	})
}

func (r *Repository) FinalizeBookingTransfer(targetCustomerID string, snapshot model.BookingTransferSnapshot) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		for _, payment := range snapshot.Payments {
			payment.CustomerID = targetCustomerID
			if err := tx.Create(&payment).Error; err != nil {
				return err
			}
		}
		result := tx.Model(&model.Booking{}).
			Where("customer_id = ? AND booking_id = ? AND status = ?", targetCustomerID, snapshot.Booking.BookingID, "cancelled").
			Update("status", snapshot.Booking.Status)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return model.ErrBookingChanged
		}
		return nil
	})
}

func (r *Repository) RestoreSourceBooking(customerID, bookingID, originalStatus string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.Booking{}).
			Where("customer_id = ? AND booking_id = ? AND status = ?", customerID, bookingID, "cancelled").
			Update("status", originalStatus)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			return nil
		}

		var booking model.Booking
		if err := tx.Where("customer_id = ? AND booking_id = ?", customerID, bookingID).First(&booking).Error; err != nil {
			return err
		}
		if booking.Status == originalStatus {
			return nil
		}
		return model.ErrBookingChanged
	})
}

func (r *Repository) DeleteBookingTransfer(targetCustomerID, bookingID string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("customer_id = ? AND booking_id = ?", targetCustomerID, bookingID).
			Delete(&model.Payment{}).Error; err != nil {
			return err
		}
		if err := tx.Where("customer_id = ? AND booking_id = ?", targetCustomerID, bookingID).
			Delete(&model.BookingItem{}).Error; err != nil {
			return err
		}
		return tx.Where("customer_id = ? AND booking_id = ?", targetCustomerID, bookingID).
			Delete(&model.Booking{}).Error
	})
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
