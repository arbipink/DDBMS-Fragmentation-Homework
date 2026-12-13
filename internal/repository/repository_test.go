package repository

import (
	"errors"
	"regexp"
	"testing"

	"ticketing-api/internal/model"

	"github.com/DATA-DOG/go-sqlmock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

const (
	testCustomerID   = "387dc94c-8a19-2de1-70b3-414e3fdb4265"
	testTicketTypeID = "e12194b1-292c-4d6b-86a0-4001d3fc27db"
)

var testUUIDPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func newMockRepository(t *testing.T) (*Repository, sqlmock.Sqlmock) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create SQL mock: %v", err)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		t.Fatalf("open GORM database: %v", err)
	}
	t.Cleanup(func() {
		mock.ExpectClose()
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close SQL mock: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet cleanup SQL expectations: %v", err)
		}
	})
	return New(db), mock
}

func expectTicketTypeRead(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM "ticket_types" WHERE ticket_type_id = $1 ORDER BY "ticket_types"."ticket_type_id" LIMIT $2`)).
		WithArgs(testTicketTypeID, 1).
		WillReturnRows(sqlmock.NewRows([]string{"ticket_type_id", "event_id", "name", "price", "capacity"}).
			AddRow(testTicketTypeID, "a12194b1-292c-4d6b-86a0-4001d3fc27db", "General", "25.50", 100))
}

func TestCreateBookingCommitsAllRecords(t *testing.T) {
	repository, mock := newMockRepository(t)
	mock.ExpectBegin()
	expectTicketTypeRead(mock)
	mock.ExpectExec(`INSERT INTO "bookings"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO "booking_items"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO "payments"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	booking, err := repository.CreateBooking(model.CreateBookingRequest{
		CustomerID: testCustomerID,
		Items:      []model.BookingItemInput{{TicketTypeID: testTicketTypeID, Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateBooking returned error: %v", err)
	}
	if booking.CustomerID != testCustomerID || booking.Status != "pending" {
		t.Fatalf("unexpected booking: %+v", booking)
	}
	if !testUUIDPattern.MatchString(booking.BookingID) {
		t.Fatalf("booking ID is not a UUID: %q", booking.BookingID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestCreateBookingRollsBackAfterItemInsertFailure(t *testing.T) {
	repository, mock := newMockRepository(t)
	mock.ExpectBegin()
	expectTicketTypeRead(mock)
	mock.ExpectExec(`INSERT INTO "bookings"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO "booking_items"`).WillReturnError(errors.New("simulated item insert failure"))
	mock.ExpectRollback()

	_, err := repository.CreateBooking(model.CreateBookingRequest{
		CustomerID: testCustomerID,
		Items:      []model.BookingItemInput{{TicketTypeID: testTicketTypeID, Quantity: 2}},
	})
	if err == nil {
		t.Fatal("CreateBooking succeeded, want the simulated insert failure")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("transaction did not follow expected rollback path: %v", err)
	}
}
