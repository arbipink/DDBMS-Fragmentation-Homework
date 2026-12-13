package model

import "time"

type Event struct {
	EventID  string    `gorm:"column:event_id;type:uuid;primaryKey" json:"event_id"`
	Title    string    `gorm:"column:title" json:"title"`
	Venue    string    `gorm:"column:venue" json:"venue"`
	StartsAt time.Time `gorm:"column:starts_at" json:"starts_at"`
}

func (Event) TableName() string { return "events" }

type TicketType struct {
	TicketTypeID string  `gorm:"column:ticket_type_id;type:uuid;primaryKey" json:"ticket_type_id"`
	EventID      string  `gorm:"column:event_id;type:uuid" json:"event_id"`
	Name         string  `gorm:"column:name" json:"name"`
	Price        float64 `gorm:"column:price" json:"price"`
	Capacity     int     `gorm:"column:capacity" json:"capacity"`
}

func (TicketType) TableName() string { return "ticket_types" }

type Booking struct {
	CustomerID string    `gorm:"column:customer_id;type:uuid;primaryKey" json:"customer_id"`
	BookingID  string    `gorm:"column:booking_id;type:uuid;primaryKey" json:"booking_id"`
	Status     string    `gorm:"column:status" json:"status"`
	CreatedAt  time.Time `gorm:"column:created_at" json:"created_at"`
}

func (Booking) TableName() string { return "bookings" }

type BookingItem struct {
	CustomerID   string  `gorm:"column:customer_id;type:uuid;primaryKey" json:"customer_id"`
	BookingID    string  `gorm:"column:booking_id;type:uuid;primaryKey" json:"booking_id"`
	TicketTypeID string  `gorm:"column:ticket_type_id;type:uuid;primaryKey" json:"ticket_type_id"`
	Quantity     int     `gorm:"column:quantity" json:"quantity"`
	UnitPrice    float64 `gorm:"column:unit_price" json:"unit_price"`
}

func (BookingItem) TableName() string { return "booking_items" }

type Payment struct {
	CustomerID        string    `gorm:"column:customer_id;type:uuid;primaryKey" json:"customer_id"`
	PaymentID         string    `gorm:"column:payment_id;type:uuid;primaryKey" json:"payment_id"`
	BookingID         string    `gorm:"column:booking_id;type:uuid" json:"booking_id"`
	Amount            float64   `gorm:"column:amount" json:"amount"`
	Status            string    `gorm:"column:status" json:"status"`
	ProviderReference *string   `gorm:"column:provider_reference" json:"provider_reference,omitempty"`
	CreatedAt         time.Time `gorm:"column:created_at" json:"created_at"`
}

func (Payment) TableName() string { return "payments" }

type BookingItemInput struct {
	TicketTypeID string `json:"ticket_type_id"`
	Quantity     int    `json:"quantity"`
}

type CreateBookingRequest struct {
	CustomerID string             `json:"customer_id"`
	Items      []BookingItemInput `json:"items"`
}

type TransferBookingRequest struct {
	SourceCustomerID string `json:"source_customer_id"`
	TargetCustomerID string `json:"target_customer_id"`
	BookingID        string `json:"booking_id"`
}

type BookingTransferSnapshot struct {
	Booking  Booking
	Items    []BookingItem
	Payments []Payment
}

type BookingTransferResult struct {
	SourceCustomerID string `json:"source_customer_id"`
	TargetCustomerID string `json:"target_customer_id"`
	BookingID        string `json:"booking_id"`
	Status           string `json:"status"`
}

type BookingSummary struct {
	Total     int64 `json:"total"`
	Paid      int64 `json:"paid"`
	Pending   int64 `json:"pending"`
	Cancelled int64 `json:"cancelled"`
}
