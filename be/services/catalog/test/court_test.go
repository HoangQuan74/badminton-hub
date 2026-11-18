package test

import (
	"context"
	"testing"

	courtDomain "github.com/kainguyen/badminton-hub/be/services/catalog/internal/domain/court"
	catalogException "github.com/kainguyen/badminton-hub/be/services/catalog/internal/exception"
	"github.com/kainguyen/badminton-hub/be/services/catalog/internal/model"
)

type courtRepositoryStub struct {
	createCalls      int
	updateCalls      int
	archiveCalls     int
	listCalls        int
	name             string
	interval         int32
	current          model.Court
	listVenue        string
	listOrganization string
	activeOnly       bool
	err              error
}

func (r *courtRepositoryStub) ListCourts(_ context.Context, venueID, organizationID string, activeOnly bool) ([]model.Court, error) {
	r.listCalls++
	r.listVenue, r.listOrganization, r.activeOnly = venueID, organizationID, activeOnly
	return []model.Court{r.current}, r.err
}

func (r *courtRepositoryStub) GetCourt(context.Context, string) (model.Court, error) {
	return r.current, r.err
}

func (r *courtRepositoryStub) CreateCourt(_ context.Context, input courtDomain.CreateCourtParams) (model.Court, error) {
	r.createCalls++
	r.name, r.interval = input.Name, input.SlotIntervalMinutes
	return model.Court{VenueID: input.VenueID, OrganizationID: input.OrganizationID, Name: input.Name, SlotIntervalMinutes: input.SlotIntervalMinutes}, r.err
}

func (r *courtRepositoryStub) UpdateCourt(_ context.Context, input courtDomain.UpdateCourtParams) (model.Court, error) {
	r.updateCalls++
	return input.Current, r.err
}

func (r *courtRepositoryStub) ArchiveCourt(_ context.Context, current model.Court) (model.Court, error) {
	r.archiveCalls++
	return current, r.err
}

func TestCreateCourtNormalizesNameAndDefaultsInterval(t *testing.T) {
	repository := &courtRepositoryStub{}
	service := courtDomain.NewService(repository)

	court, err := service.CreateCourt(context.Background(), ownerActor("venue", "organization"), "venue", courtDomain.CreateCourtInput{Name: "  Sân 4  "})
	if err != nil {
		t.Fatalf("CreateCourt() error = %v", err)
	}
	if court.Name != "Sân 4" || repository.name != "Sân 4" {
		t.Fatalf("name = %q, want trimmed Sân 4", court.Name)
	}
	if repository.interval != 30 || court.SlotIntervalMinutes != 30 {
		t.Fatalf("interval = %d, want 30", court.SlotIntervalMinutes)
	}
	if repository.createCalls != 1 {
		t.Fatalf("create calls = %d, want 1", repository.createCalls)
	}
}

func TestCreateCourtRejectsInvalidIntervalBeforeRepository(t *testing.T) {
	repository := &courtRepositoryStub{}
	service := courtDomain.NewService(repository)

	_, err := service.CreateCourt(context.Background(), ownerActor("venue", "organization"), "venue", courtDomain.CreateCourtInput{Name: "Sân 4", SlotIntervalMinutes: 20})
	if err != catalogException.ErrInvalidInput {
		t.Fatalf("error = %v, want ErrInvalidInput", err)
	}
	if repository.createCalls != 0 {
		t.Fatalf("create calls = %d, want 0", repository.createCalls)
	}
}
