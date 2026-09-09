package companies

import (
	"context"
	"errors"
	"testing"
	"time"
)

type detailRepositoryStub struct {
	gotID   int64
	params  UpdateParams
	result  CreatedCompany
	err     error
	gets    int
	updates int
}

func (s *detailRepositoryStub) GetCompanyByID(_ context.Context, id int64) (CreatedCompany, error) {
	s.gets++
	s.gotID = id
	return s.result, s.err
}

func (s *detailRepositoryStub) UpdateCompany(_ context.Context, id int64, params UpdateParams) (CreatedCompany, error) {
	s.updates++
	s.gotID, s.params = id, params
	return s.result, s.err
}

func TestDetailServiceGetAndUpdate(t *testing.T) {
	now := time.Now().UTC()
	repository := &detailRepositoryStub{result: CreatedCompany{ID: 4}}
	service := NewDetailService(repository)
	actor := AdminActor{UserID: 1, Role: "ADMIN"}
	if company, err := service.Get(context.Background(), actor, 4); err != nil || company.ID != 4 || repository.gets != 1 {
		t.Fatal("get company")
	}
	email, phone := "Sales@Example.INVALID", " +41 00 "
	company, err := service.Update(context.Background(), actor, 4, UpdateInput{
		Name: " Company ", Email: &email, Phone: &phone, Address: " Rue ", PostalCode: " 1000 ",
		Locality: " Lausanne ", Country: " Suisse ", ExpectedUpdatedAt: now,
	})
	if err != nil || company.ID != 4 || repository.updates != 1 {
		t.Fatal("update company")
	}
	params := repository.params
	if params.Name != "Company" || params.Email == nil || *params.Email != "sales@example.invalid" ||
		params.Phone == nil || *params.Phone != "+41 00" || params.Address != "Rue" || !params.ExpectedUpdatedAt.Equal(now) {
		t.Fatal("normalized update")
	}
}

func TestDetailServiceRejectsInvalidDataAndActor(t *testing.T) {
	now := time.Now().UTC()
	valid := UpdateInput{Name: "Company", Address: "Rue", PostalCode: "1000", Locality: "Lausanne", Country: "Suisse", ExpectedUpdatedAt: now}
	for _, test := range []struct {
		name  string
		actor AdminActor
		id    int64
		edit  func(*UpdateInput)
	}{
		{"non_admin", AdminActor{UserID: 2, Role: "USER"}, 1, nil},
		{"invalid_id", AdminActor{UserID: 1, Role: "ADMIN"}, 0, nil},
		{"missing_version", AdminActor{UserID: 1, Role: "ADMIN"}, 1, func(x *UpdateInput) { x.ExpectedUpdatedAt = time.Time{} }},
		{"blank_name", AdminActor{UserID: 1, Role: "ADMIN"}, 1, func(x *UpdateInput) { x.Name = " " }},
		{"blank_address", AdminActor{UserID: 1, Role: "ADMIN"}, 1, func(x *UpdateInput) { x.Address = " " }},
		{"email_space", AdminActor{UserID: 1, Role: "ADMIN"}, 1, func(x *UpdateInput) { value := " sales@example.invalid "; x.Email = &value }},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := valid
			if test.edit != nil {
				test.edit(&input)
			}
			repository := &detailRepositoryStub{}
			_, err := NewDetailService(repository).Update(context.Background(), test.actor, test.id, input)
			if err == nil || repository.updates != 0 {
				t.Fatal("invalid update reached repository")
			}
		})
	}
}

func TestDetailServicePreservesPublicErrors(t *testing.T) {
	for _, expected := range []error{ErrCompanyNotFound, ErrCompanyStale} {
		repository := &detailRepositoryStub{err: expected}
		_, err := NewDetailService(repository).Update(context.Background(), AdminActor{UserID: 1, Role: "ADMIN"}, 1,
			UpdateInput{Name: "Company", Address: "Rue", PostalCode: "1", Locality: "L", Country: "C", ExpectedUpdatedAt: time.Now()})
		if !errors.Is(err, expected) {
			t.Fatal("public error mapping")
		}
	}
}
