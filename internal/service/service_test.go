package service

import (
	"errors"
	"reflect"
	"testing"

	"ticketing-api/internal/model"
)

const (
	sagaSourceCustomer = "387dc94c-8a19-2de1-70b3-414e3fdb4265"
	sagaTargetCustomer = "12345678-8a19-2de1-70b3-414e3fdb4265"
	sagaBookingID      = "6b9986a3-938b-4bfb-84e2-234a0c428561"
)

type fakeTransferRepository struct {
	differentShards bool
	shardErr        error
	snapshot        model.BookingTransferSnapshot
	snapshotErr     error
	stageErr        error
	cancelErr       error
	finalizeErr     error
	restoreErr      error
	deleteErr       error
	calls           []string
}

func (f *fakeTransferRepository) CreateBooking(model.CreateBookingRequest) (model.Booking, error) {
	return model.Booking{}, nil
}

func (f *fakeTransferRepository) CustomersOnDifferentShards(string, string) (bool, error) {
	f.calls = append(f.calls, "shard-check")
	return f.differentShards, f.shardErr
}

func (f *fakeTransferRepository) GetBookingTransferSnapshot(string, string) (model.BookingTransferSnapshot, error) {
	f.calls = append(f.calls, "snapshot")
	return f.snapshot, f.snapshotErr
}

func (f *fakeTransferRepository) StageBookingTransfer(string, model.BookingTransferSnapshot) error {
	f.calls = append(f.calls, "stage-target")
	return f.stageErr
}

func (f *fakeTransferRepository) CancelSourceBooking(string, string, string) error {
	f.calls = append(f.calls, "cancel-source")
	return f.cancelErr
}

func (f *fakeTransferRepository) FinalizeBookingTransfer(string, model.BookingTransferSnapshot) error {
	f.calls = append(f.calls, "finalize-target")
	return f.finalizeErr
}

func (f *fakeTransferRepository) RestoreSourceBooking(string, string, string) error {
	f.calls = append(f.calls, "restore-source")
	return f.restoreErr
}

func (f *fakeTransferRepository) DeleteBookingTransfer(string, string) error {
	f.calls = append(f.calls, "delete-target")
	return f.deleteErr
}

func (f *fakeTransferRepository) ListBookingsByCustomer(string) ([]model.Booking, error) {
	return nil, nil
}

func (f *fakeTransferRepository) GetBookingSummary() (model.BookingSummary, error) {
	return model.BookingSummary{}, nil
}

func (f *fakeTransferRepository) ListEvents() ([]model.Event, error) { return nil, nil }

func (f *fakeTransferRepository) ListTicketTypes(string) ([]model.TicketType, error) {
	return nil, nil
}

func TestTransferBookingRejectsSameShard(t *testing.T) {
	repository := &fakeTransferRepository{}
	_, err := New(repository).TransferBooking(model.TransferBookingRequest{
		SourceCustomerID: sagaSourceCustomer,
		TargetCustomerID: sagaTargetCustomer,
		BookingID:        sagaBookingID,
	})
	if !errors.Is(err, model.ErrCustomersOnSameShard) {
		t.Fatalf("error = %v, want ErrCustomersOnSameShard", err)
	}
	if !reflect.DeepEqual(repository.calls, []string{"shard-check"}) {
		t.Fatalf("unexpected calls for same-shard transfer: %v", repository.calls)
	}
}

func TestTransferBookingSagaSuccess(t *testing.T) {
	repository := &fakeTransferRepository{differentShards: true, snapshot: model.BookingTransferSnapshot{
		Booking: model.Booking{CustomerID: sagaSourceCustomer, BookingID: sagaBookingID, Status: "paid"},
	}}
	request := model.TransferBookingRequest{
		SourceCustomerID: sagaSourceCustomer,
		TargetCustomerID: sagaTargetCustomer,
		BookingID:        sagaBookingID,
	}

	result, err := New(repository).TransferBooking(request)
	if err != nil {
		t.Fatalf("TransferBooking returned error: %v", err)
	}
	wantCalls := []string{"shard-check", "snapshot", "stage-target", "cancel-source", "finalize-target"}
	if !reflect.DeepEqual(repository.calls, wantCalls) {
		t.Fatalf("Saga calls = %v, want %v", repository.calls, wantCalls)
	}
	if result.TargetCustomerID != sagaTargetCustomer || result.BookingID != sagaBookingID || result.Status != "paid" {
		t.Fatalf("unexpected transfer result: %+v", result)
	}
}

func TestTransferBookingCompensatesFailedSourceCancellation(t *testing.T) {
	repository := &fakeTransferRepository{
		differentShards: true,
		snapshot:        model.BookingTransferSnapshot{Booking: model.Booking{Status: "paid"}},
		cancelErr:       errors.New("source cancellation failed"),
	}
	_, err := New(repository).TransferBooking(model.TransferBookingRequest{
		SourceCustomerID: sagaSourceCustomer,
		TargetCustomerID: sagaTargetCustomer,
		BookingID:        sagaBookingID,
	})
	if err == nil || errors.Is(err, ErrTransferNeedsRecovery) {
		t.Fatalf("error = %v, want source failure with successful compensation", err)
	}
	wantCalls := []string{"shard-check", "snapshot", "stage-target", "cancel-source", "delete-target", "restore-source"}
	if !reflect.DeepEqual(repository.calls, wantCalls) {
		t.Fatalf("Saga calls = %v, want %v", repository.calls, wantCalls)
	}
}

func TestTransferBookingCompensatesFailedFinalization(t *testing.T) {
	repository := &fakeTransferRepository{
		differentShards: true,
		snapshot:        model.BookingTransferSnapshot{Booking: model.Booking{Status: "paid"}},
		finalizeErr:     errors.New("destination payment insert failed"),
	}
	_, err := New(repository).TransferBooking(model.TransferBookingRequest{
		SourceCustomerID: sagaSourceCustomer,
		TargetCustomerID: sagaTargetCustomer,
		BookingID:        sagaBookingID,
	})
	if err == nil || errors.Is(err, ErrTransferNeedsRecovery) {
		t.Fatalf("error = %v, want original failure with successful compensation", err)
	}
	wantCalls := []string{"shard-check", "snapshot", "stage-target", "cancel-source", "finalize-target", "delete-target", "restore-source"}
	if !reflect.DeepEqual(repository.calls, wantCalls) {
		t.Fatalf("Saga calls = %v, want %v", repository.calls, wantCalls)
	}
}

func TestTransferBookingFlagsFailedCompensation(t *testing.T) {
	repository := &fakeTransferRepository{
		differentShards: true,
		snapshot:        model.BookingTransferSnapshot{Booking: model.Booking{Status: "paid"}},
		finalizeErr:     errors.New("destination activation failed"),
		restoreErr:      errors.New("source restore failed"),
	}
	_, err := New(repository).TransferBooking(model.TransferBookingRequest{
		SourceCustomerID: sagaSourceCustomer,
		TargetCustomerID: sagaTargetCustomer,
		BookingID:        sagaBookingID,
	})
	if !errors.Is(err, ErrTransferNeedsRecovery) {
		t.Fatalf("error = %v, want ErrTransferNeedsRecovery", err)
	}
	wantCalls := []string{"shard-check", "snapshot", "stage-target", "cancel-source", "finalize-target", "delete-target", "restore-source"}
	if !reflect.DeepEqual(repository.calls, wantCalls) {
		t.Fatalf("Saga calls = %v, want %v", repository.calls, wantCalls)
	}
}
