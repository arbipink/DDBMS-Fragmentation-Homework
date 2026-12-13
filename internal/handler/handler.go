package handler

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"ticketing-api/internal/model"
)

type service interface {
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
