package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strings"

	"ticketing-api/internal/model"
	bookingservice "ticketing-api/internal/service"
)

type service interface {
	CreateBooking(request model.CreateBookingRequest) (model.Booking, error)
	TransferBooking(request model.TransferBookingRequest) (model.BookingTransferResult, error)
	ListBookingsByCustomer(customerID string) ([]model.Booking, error)
	GetBookingSummary() (model.BookingSummary, error)
	ListEvents() ([]model.Event, error)
	ListTicketTypes(eventID string) ([]model.TicketType, error)
}

type Handler struct {
	service service
}

func New(service service) *Handler {
	return &Handler{service: service}
}

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")

	switch {
	case path == "bookings/transfer":
		h.onlyPost(w, r, h.transferBooking)
	case path == "bookings":
		h.onlyPost(w, r, h.createBooking)
	case path == "events":
		h.onlyGet(w, r, h.listEvents)
	case path == "ticket-types":
		h.onlyGet(w, r, h.listTicketTypes)
	case path == "bookings/summary":
		h.onlyGet(w, r, h.bookingSummary)
	case strings.HasPrefix(path, "customers/") && strings.HasSuffix(path, "/bookings"):
		h.onlyGet(w, r, h.bookingsByCustomer)
	default:
		http.NotFound(w, r)
	}
}

func (h *Handler) onlyPost(w http.ResponseWriter, r *http.Request, fn http.HandlerFunc) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	fn(w, r)
}

func (h *Handler) transferBooking(w http.ResponseWriter, r *http.Request) {
	var request model.TransferBookingRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain a single JSON object")
		return
	}
	if !uuidPattern.MatchString(request.SourceCustomerID) || !uuidPattern.MatchString(request.TargetCustomerID) || !uuidPattern.MatchString(request.BookingID) {
		writeError(w, http.StatusBadRequest, "source_customer_id, target_customer_id, and booking_id must be UUIDs")
		return
	}
	if strings.EqualFold(request.SourceCustomerID, request.TargetCustomerID) {
		writeError(w, http.StatusBadRequest, "source_customer_id and target_customer_id must be different")
		return
	}

	result, err := h.service.TransferBooking(request)
	if err != nil {
		switch {
		case errors.Is(err, model.ErrBookingNotFound):
			writeError(w, http.StatusNotFound, "booking not found")
		case errors.Is(err, model.ErrBookingNotTransferable), errors.Is(err, model.ErrBookingChanged), errors.Is(err, model.ErrCustomersOnSameShard):
			writeError(w, http.StatusConflict, "booking cannot be transferred")
		case errors.Is(err, bookingservice.ErrTransferNeedsRecovery):
			writeError(w, http.StatusInternalServerError, "transfer compensation failed; manual reconciliation is required")
		default:
			writeError(w, http.StatusInternalServerError, "failed to transfer booking")
		}
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) createBooking(w http.ResponseWriter, r *http.Request) {
	var request model.CreateBookingRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "request must contain a single JSON object")
		return
	}
	if !uuidPattern.MatchString(request.CustomerID) {
		writeError(w, http.StatusBadRequest, "customer_id must be a UUID")
		return
	}
	if len(request.Items) == 0 || len(request.Items) > 50 {
		writeError(w, http.StatusBadRequest, "items must contain between 1 and 50 entries")
		return
	}
	seen := make(map[string]struct{}, len(request.Items))
	for _, item := range request.Items {
		if !uuidPattern.MatchString(item.TicketTypeID) {
			writeError(w, http.StatusBadRequest, "ticket_type_id must be a UUID")
			return
		}
		if item.Quantity < 1 {
			writeError(w, http.StatusBadRequest, "quantity must be greater than zero")
			return
		}
		if _, exists := seen[item.TicketTypeID]; exists {
			writeError(w, http.StatusBadRequest, "ticket_type_id values must be unique")
			return
		}
		seen[item.TicketTypeID] = struct{}{}
	}

	booking, err := h.service.CreateBooking(request)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create booking")
		return
	}
	writeJSON(w, http.StatusCreated, booking)
}

func (h *Handler) onlyGet(w http.ResponseWriter, r *http.Request, fn http.HandlerFunc) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	fn(w, r)
}

func (h *Handler) listEvents(w http.ResponseWriter, _ *http.Request) {
	result, err := h.service.ListEvents()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to query events")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) listTicketTypes(w http.ResponseWriter, r *http.Request) {
	eventID := r.URL.Query().Get("event_id")
	if eventID != "" && !uuidPattern.MatchString(eventID) {
		writeError(w, http.StatusBadRequest, "event_id must be a UUID")
		return
	}
	result, err := h.service.ListTicketTypes(eventID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to query ticket types")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) bookingSummary(w http.ResponseWriter, _ *http.Request) {
	result, err := h.service.GetBookingSummary()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to query booking summary")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) bookingsByCustomer(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 3 || parts[0] != "customers" || parts[2] != "bookings" || !uuidPattern.MatchString(parts[1]) {
		writeError(w, http.StatusBadRequest, "customer_id must be a UUID")
		return
	}
	result, err := h.service.ListBookingsByCustomer(parts[1])
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to query customer bookings")
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
