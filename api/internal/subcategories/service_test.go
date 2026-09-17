package subcategories_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/subcategories"
)

type serviceRepositoryDouble struct {
	ctx           context.Context
	categoryID    int64
	id            int64
	name          string
	active        bool
	createResult  subcategories.Subcategory
	listResult    []subcategories.Subcategory
	updateResult  subcategories.Subcategory
	createErr     error
	listErr       error
	updateErr     error
	deleteErr     error
	createCalls   int
	listCalls     int
	updateCalls   int
	deleteCalls   int
	reorderResult []subcategories.Subcategory
	reorderErr    error
	reorderCalls  int
	ids           []int64
}

func (r *serviceRepositoryDouble) Create(ctx context.Context, _ catalogaudience.Audience, categoryID int64, name string, active bool) (subcategories.Subcategory, error) {
	r.ctx, r.categoryID, r.name, r.active = ctx, categoryID, name, active
	r.createCalls++
	return r.createResult, r.createErr
}
func (r *serviceRepositoryDouble) List(ctx context.Context, _ catalogaudience.Audience) ([]subcategories.Subcategory, error) {
	r.ctx = ctx
	r.listCalls++
	return r.listResult, r.listErr
}
func (r *serviceRepositoryDouble) Update(ctx context.Context, _ catalogaudience.Audience, id, categoryID int64, name string, active bool, _ time.Time) (subcategories.Subcategory, error) {
	r.ctx, r.id, r.categoryID, r.name, r.active = ctx, id, categoryID, name, active
	r.updateCalls++
	return r.updateResult, r.updateErr
}
func (r *serviceRepositoryDouble) Delete(ctx context.Context, _ catalogaudience.Audience, id int64, _ time.Time) error {
	r.ctx, r.id = ctx, id
	r.deleteCalls++
	return r.deleteErr
}
func (r *serviceRepositoryDouble) Reorder(ctx context.Context, _ catalogaudience.Audience, categoryID int64, ids []int64) ([]subcategories.Subcategory, error) {
	r.ctx, r.categoryID, r.ids = ctx, categoryID, append([]int64(nil), ids...)
	r.reorderCalls++
	return r.reorderResult, r.reorderErr
}

var _ subcategories.SubcategoryRepository = (*subcategories.Repository)(nil)

func TestServiceReorderValidatesAndDelegates(t *testing.T) {
	want := []subcategories.Subcategory{{ID: 2}, {ID: 1}}
	repository := &serviceRepositoryDouble{reorderResult: want}
	got, err := subcategories.NewService(repository).Reorder(context.Background(), catalogaudience.Company, 9, []int64{2, 1})
	if err != nil || !reflect.DeepEqual(got, want) || repository.categoryID != 9 || !reflect.DeepEqual(repository.ids, []int64{2, 1}) || repository.reorderCalls != 1 {
		t.Fatalf("got=%v ids=%v err=%v", got, repository.ids, err)
	}
	for _, tc := range []struct {
		categoryID int64
		ids        []int64
	}{{0, []int64{1}}, {9, nil}, {9, []int64{}}, {9, []int64{0}}, {9, []int64{1, 1}}} {
		repository = &serviceRepositoryDouble{}
		got, err = subcategories.NewService(repository).Reorder(context.Background(), catalogaudience.Individual, tc.categoryID, tc.ids)
		if !errors.Is(err, subcategories.ErrInvalidSubcategoryOrder) || got != nil || repository.reorderCalls != 0 {
			t.Fatalf("case=%+v got=%v err=%v", tc, got, err)
		}
	}
}

func TestCreateNormalizesAndValidatesName(t *testing.T) {
	validUTF8 := "é"
	invalidUTF8 := string([]byte{0xff})
	for _, tc := range []struct {
		name  string
		input string
		want  string
		valid bool
	}{
		{"unchanged", "Frais", "Frais", true},
		{"ascii_spaces", "  Frais  ", "Frais", true},
		{"internal_spaces", "  Produits  frais  ", "Produits  frais", true},
		{"empty", "", "", false},
		{"one_space", " ", "", false},
		{"spaces_only", "   ", "", false},
		{"invalid_utf8", invalidUTF8, "", false},
		{"ascii_255", strings.Repeat("a", 255), strings.Repeat("a", 255), true},
		{"ascii_256", strings.Repeat("a", 256), "", false},
		{"multibyte_255", strings.Repeat(validUTF8, 255), strings.Repeat(validUTF8, 255), true},
		{"multibyte_256", strings.Repeat(validUTF8, 256), "", false},
		{"tabs", "\tFrais\t", "\tFrais\t", true},
		{"nbsp", "\u00a0Frais\u00a0", "\u00a0Frais\u00a0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository := &serviceRepositoryDouble{createResult: subcategories.Subcategory{Name: tc.want, Active: true}}
			ctx := context.Background()
			got, err := subcategories.NewService(repository).Create(ctx, catalogaudience.Individual, 17, tc.input, true)
			if tc.valid {
				if err != nil || got.Name != tc.want || repository.name != tc.want || repository.categoryID != 17 || repository.ctx != ctx || repository.createCalls != 1 {
					t.Fatal("nom valide, categoryID ou contexte mal transmis")
				}
				if utf8.RuneCountInString(repository.name) > 255 {
					t.Fatal("nom trop long transmis")
				}
				return
			}
			if !errors.Is(err, subcategories.ErrInvalidSubcategoryName) || got != (subcategories.Subcategory{}) || repository.createCalls != 0 {
				t.Fatal("nom invalide accepté ou repository appelé")
			}
		})
	}
}

func TestCreateResultErrorsAndZeroCategoryID(t *testing.T) {
	ctx := context.Background()
	want := subcategories.Subcategory{ID: 8, CategoryID: 0, Name: "Frais", Active: true}
	repository := &serviceRepositoryDouble{createResult: want}
	got, err := subcategories.NewService(repository).Create(ctx, catalogaudience.Individual, 0, " Frais ", false)
	if err != nil || got != want || repository.categoryID != 0 || repository.ctx != ctx || repository.createCalls != 1 {
		t.Fatal("categoryID=0, résultat ou contexte non transmis")
	}

	for _, cause := range []error{subcategories.ErrParentCategoryNotFound, subcategories.ErrSubcategoryNameConflict, errors.New("technical create")} {
		repository := &serviceRepositoryDouble{createErr: cause}
		got, err := subcategories.NewService(repository).Create(ctx, catalogaudience.Individual, 4, "Valide", true)
		if got != (subcategories.Subcategory{}) || err != cause || !errors.Is(err, cause) || repository.createCalls != 1 {
			t.Fatal("erreur Create modifiée ou non propagée")
		}
	}
}

func TestServiceList(t *testing.T) {
	ctx := context.Background()
	want := []subcategories.Subcategory{{ID: 9, CategoryID: 4, Name: "Deuxième"}, {ID: 1, CategoryID: 2, Name: "Première"}}
	repository := &serviceRepositoryDouble{listResult: want}
	got, err := subcategories.NewService(repository).List(ctx, catalogaudience.Individual)
	if err != nil || !reflect.DeepEqual(got, want) || repository.ctx != ctx || repository.listCalls != 1 {
		t.Fatal("List a trié, filtré ou remplacé le résultat")
	}

	empty := make([]subcategories.Subcategory, 0)
	repository = &serviceRepositoryDouble{listResult: empty}
	got, err = subcategories.NewService(repository).List(ctx, catalogaudience.Individual)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("slice vide non nil perdue")
	}

	cause := errors.New("technical list")
	repository = &serviceRepositoryDouble{listErr: cause}
	got, err = subcategories.NewService(repository).List(ctx, catalogaudience.Individual)
	if got != nil || err != cause || !errors.Is(err, cause) || repository.listCalls != 1 {
		t.Fatal("erreur List modifiée ou non propagée")
	}
}

func TestServiceUpdate(t *testing.T) {
	ctx := context.Background()
	for _, active := range []bool{false, true} {
		repository := &serviceRepositoryDouble{updateResult: subcategories.Subcategory{ID: 12, CategoryID: 7, Name: "Sodas", Active: active}}
		got, err := subcategories.NewService(repository).Update(ctx, catalogaudience.Individual, 12, 7, "  Sodas  ", active, time.Now())
		if err != nil || got != repository.updateResult || repository.ctx != ctx || repository.id != 12 || repository.name != "Sodas" || repository.active != active || repository.updateCalls != 1 {
			t.Fatal("Update n'a pas transmis exactement id, nom, active ou contexte")
		}
	}
}

func TestUpdateInvalidNameAndErrors(t *testing.T) {
	for _, name := range []string{"", "   ", strings.Repeat("é", 256), string([]byte{0xff})} {
		repository := &serviceRepositoryDouble{}
		got, err := subcategories.NewService(repository).Update(context.Background(), catalogaudience.Individual, 12, 7, name, false, time.Now())
		if got != (subcategories.Subcategory{}) || !errors.Is(err, subcategories.ErrInvalidSubcategoryName) || repository.updateCalls != 0 {
			t.Fatal("Update invalide a appelé le repository")
		}
	}

	for _, cause := range []error{subcategories.ErrSubcategoryNotFound, subcategories.ErrSubcategoryNameConflict, errors.New("technical update")} {
		repository := &serviceRepositoryDouble{updateErr: cause}
		got, err := subcategories.NewService(repository).Update(context.Background(), catalogaudience.Individual, 0, 7, "Valide", false, time.Now())
		if got != (subcategories.Subcategory{}) || err != cause || !errors.Is(err, cause) || repository.updateCalls != 1 || repository.id != 0 {
			t.Fatal("erreur Update ou id=0 modifié")
		}
	}
}

func TestDeleteAndZeroID(t *testing.T) {
	ctx := context.Background()
	for _, cause := range []error{nil, subcategories.ErrSubcategoryNotFound, subcategories.ErrSubcategoryInUse, errors.New("technical delete")} {
		repository := &serviceRepositoryDouble{deleteErr: cause}
		err := subcategories.NewService(repository).Delete(ctx, catalogaudience.Individual, 0, time.Now())
		if err != cause || !errors.Is(err, cause) || repository.ctx != ctx || repository.id != 0 || repository.deleteCalls != 1 || repository.createCalls+repository.listCalls+repository.updateCalls != 0 {
			t.Fatal("Delete a modifié id, erreur, contexte ou appelé une autre opération")
		}
	}
}
