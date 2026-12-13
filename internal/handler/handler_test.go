package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ticketing-api/internal/model"
)

type fakeService struct {
	booking       model.Booking
	transfer      model.BookingTransferResult
	err           error
	request       model.CreateBookingRequest
	transferReq   model.TransferBookingRequest
	calls         int
	transferCalls int
}

func (f *fakeService) CreateBooking(request model.CreateBookingRequest) (model.Booking, error) {
	f.calls++
	f.request = request
	return f.booking, f.err
}

func (f *fakeService) TransferBooking(request model.TransferBookingRequest) (model.BookingTransferResult, error) {
	f.transferCalls++
	f.transferReq = request
	return f.transfer, f.err
}

func (f *fakeService) ListBookingsByCustomer(string) ([]model.Booking, error) {
	return nil, nil
}

func (f *fakeService) GetBookingSummary() (model.BookingSummary, error) {
	return model.BookingSummary{}, nil
}

func (f *fakeService) ListEvents() ([]model.Event, error) { return nil, nil }

func (f *fakeService) ListTicketTypes(string) ([]model.TicketType, error) { return nil, nil }

func TestCreateBookingSuccess(t *testing.T) {
	const body = `{"customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","items":[{"ticket_type_id":"e12194b1-292c-4d6b-86a0-4001d3fc27db","quantity":2}]}`
	service := &fakeService{booking: model.Booking{
		CustomerID: "387dc94c-8a19-2de1-70b3-414e3fdb4265",
		BookingID:  "6b9986a3-938b-4bfb-84e2-234a0c428561",
		Status:     "pending",
		CreatedAt:  time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
	}}
	req := httptest.NewRequest(http.MethodPost, "/bookings", strings.NewReader(body))
	res := httptest.NewRecorder()

	New(service).ServeHTTP(res, req)

	if res.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body: %s", res.Code, http.StatusCreated, res.Body.String())
	}
	if service.calls != 1 {
		t.Fatalf("CreateBooking calls = %d, want 1", service.calls)
	}
	if service.request.CustomerID != "387dc94c-8a19-2de1-70b3-414e3fdb4265" || len(service.request.Items) != 1 || service.request.Items[0].Quantity != 2 {
		t.Fatalf("unexpected service request: %+v", service.request)
	}
	if !strings.Contains(res.Body.String(), `"booking_id":"6b9986a3-938b-4bfb-84e2-234a0c428561"`) {
		t.Fatalf("response does not contain created booking: %s", res.Body.String())
	}
}

func TestCreateBookingFailure(t *testing.T) {
	const body = `{"customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","items":[{"ticket_type_id":"e12194b1-292c-4d6b-86a0-4001d3fc27db","quantity":1}]}`
	service := &fakeService{err: errors.New("insert payment failed")}
	req := httptest.NewRequest(http.MethodPost, "/bookings", strings.NewReader(body))
	res := httptest.NewRecorder()

	New(service).ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body: %s", res.Code, http.StatusInternalServerError, res.Body.String())
	}
	if service.calls != 1 {
		t.Fatalf("CreateBooking calls = %d, want 1", service.calls)
	}
	if strings.Contains(res.Body.String(), "insert payment failed") {
		t.Fatalf("internal error leaked in response: %s", res.Body.String())
	}
}

func TestTransferBookingSuccess(t *testing.T) {
	const body = `{"source_customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","target_customer_id":"12345678-8a19-2de1-70b3-414e3fdb4265","booking_id":"6b9986a3-938b-4bfb-84e2-234a0c428561"}`
	service := &fakeService{transfer: model.BookingTransferResult{
		SourceCustomerID: "387dc94c-8a19-2de1-70b3-414e3fdb4265",
		TargetCustomerID: "12345678-8a19-2de1-70b3-414e3fdb4265",
		BookingID:        "6b9986a3-938b-4bfb-84e2-234a0c428561",
		Status:           "paid",
	}}
	req := httptest.NewRequest(http.MethodPost, "/bookings/transfer", strings.NewReader(body))
	res := httptest.NewRecorder()

	New(service).ServeHTTP(res, req)

	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", res.Code, http.StatusOK, res.Body.String())
	}
	if service.transferCalls != 1 || service.transferReq.SourceCustomerID == "" || service.transferReq.TargetCustomerID == "" {
		t.Fatalf("unexpected transfer service call: %+v", service.transferReq)
	}
	if !strings.Contains(res.Body.String(), `"target_customer_id":"12345678-8a19-2de1-70b3-414e3fdb4265"`) {
		t.Fatalf("response does not contain transfer result: %s", res.Body.String())
	}
}

func TestTransferBookingReportsCompensationFailure(t *testing.T) {
	const body = `{"source_customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","target_customer_id":"12345678-8a19-2de1-70b3-414e3fdb4265","booking_id":"6b9986a3-938b-4bfb-84e2-234a0c428561"}`
	service := &fakeService{err: model.ErrTransferNeedsRecovery}
	req := httptest.NewRequest(http.MethodPost, "/bookings/transfer", strings.NewReader(body))
	res := httptest.NewRecorder()

	New(service).ServeHTTP(res, req)

	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d; body: %s", res.Code, http.StatusInternalServerError, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), "manual reconciliation is required") {
		t.Fatalf("response should indicate manual reconciliation: %s", res.Body.String())
	}
}

func TestTransferBookingRejectsSameCustomer(t *testing.T) {
	const body = `{"source_customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","target_customer_id":"387dc94c-8a19-2de1-70b3-414e3fdb4265","booking_id":"6b9986a3-938b-4bfb-84e2-234a0c428561"}`
	service := &fakeService{}
	req := httptest.NewRequest(http.MethodPost, "/bookings/transfer", strings.NewReader(body))
	res := httptest.NewRecorder()

	New(service).ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
	if service.transferCalls != 0 {
		t.Fatal("TransferBooking called for identical source and target")
	}
}

func TestCreateBookingRejectsInvalidRequest(t *testing.T) {
	service := &fakeService{}
	req := httptest.NewRequest(http.MethodPost, "/bookings", strings.NewReader(`{"customer_id":"not-a-uuid","items":[]}`))
	res := httptest.NewRecorder()

	New(service).ServeHTTP(res, req)

	if res.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
	}
	if service.calls != 0 {
		t.Fatalf("CreateBooking called %d times for invalid request", service.calls)
	}
}
