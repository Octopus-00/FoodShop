package categories_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"foodshop/api/internal/catalogaudience"
	"foodshop/api/internal/categories"
)

type serviceRepositoryDouble struct {
	ctx           context.Context
	name          string
	id            int64
	active        bool
	createResult  categories.Category
	listResult    []categories.Category
	updateResult  categories.Category
	createErr     error
	listErr       error
	updateErr     error
	deleteErr     error
	createCalls   int
	listCalls     int
	updateCalls   int
	deleteCalls   int
	reorderResult []categories.Category
	reorderErr    error
	reorderCalls  int
	ids           []int64
}

func (r *serviceRepositoryDouble) Create(ctx context.Context, _ catalogaudience.Audience, name string, active bool) (categories.Category, error) {
	r.ctx, r.name, r.active = ctx, name, active
	r.createCalls++
	return r.createResult, r.createErr
}

func (r *serviceRepositoryDouble) List(ctx context.Context, _ catalogaudience.Audience) ([]categories.Category, error) {
	r.ctx = ctx
	r.listCalls++
	return r.listResult, r.listErr
}

func (r *serviceRepositoryDouble) Update(ctx context.Context, _ catalogaudience.Audience, id int64, name string, active bool, _ time.Time) (categories.Category, error) {
	r.ctx, r.id, r.name, r.active = ctx, id, name, active
	r.updateCalls++
	return r.updateResult, r.updateErr
}

func (r *serviceRepositoryDouble) Delete(ctx context.Context, _ catalogaudience.Audience, id int64, _ time.Time) error {
	r.ctx, r.id = ctx, id
	r.deleteCalls++
	return r.deleteErr
}
func (r *serviceRepositoryDouble) Reorder(ctx context.Context, _ catalogaudience.Audience, ids []int64) ([]categories.Category, error) {
	r.ctx, r.ids = ctx, append([]int64(nil), ids...)
	r.reorderCalls++
	return r.reorderResult, r.reorderErr
}

var _ categories.CategoryRepository = (*categories.Repository)(nil)

func TestServiceReorderValidatesAndDelegates(t *testing.T) {
	want := []categories.Category{{ID: 2}, {ID: 1}}
	repo := &serviceRepositoryDouble{reorderResult: want}
	got, err := categories.NewService(repo).Reorder(context.Background(), catalogaudience.Company, []int64{2, 1})
	if err != nil || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(repo.ids, []int64{2, 1}) || repo.reorderCalls != 1 {
		t.Fatalf("got=%v ids=%v err=%v", got, repo.ids, err)
	}
	for _, ids := range [][]int64{nil, {}, {0}, {-1}, {1, 1}} {
		repo = &serviceRepositoryDouble{}
		got, err = categories.NewService(repo).Reorder(context.Background(), catalogaudience.Individual, ids)
		if !errors.Is(err, categories.ErrInvalidCategoryOrder) || got != nil || repo.reorderCalls != 0 {
			t.Fatalf("ids=%v got=%v err=%v", ids, got, err)
		}
	}
}

func TestCreateNormalizesAndValidatesName(t *testing.T) {
	validUTF8 := string([]byte{0xc3, 0xa9})
	invalidUTF8 := string([]byte{0xff})
	for _, tc := range []struct {
		name  string
		input string
		want  string
		valid bool
	}{
		{"unchanged", "Boissons", "Boissons", true},
		{"ascii_spaces", "  Boissons  ", "Boissons", true},
		{"internal_spaces", "Boissons gazeuses", "Boissons gazeuses", true},
		{"empty", "", "", false},
		{"spaces_only", "    ", "", false},
		{"invalid_utf8", invalidUTF8, "", false},
		{"ascii_255", strings.Repeat("a", 255), strings.Repeat("a", 255), true},
		{"ascii_256", strings.Repeat("a", 256), "", false},
		{"multibyte_255", strings.Repeat(validUTF8, 255), strings.Repeat(validUTF8, 255), true},
		{"multibyte_256", strings.Repeat(validUTF8, 256), "", false},
		{"tabs_preserved", "\tBoissons\t", "\tBoissons\t", true},
		{"nbsp_preserved", "\u00a0Boissons\u00a0", "\u00a0Boissons\u00a0", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &serviceRepositoryDouble{createResult: categories.Category{Name: tc.want, Active: true}}
			got, err := categories.NewService(repo).Create(context.Background(), catalogaudience.Individual, tc.input, true)
			if tc.valid {
				if err != nil || got.Name != tc.want || repo.name != tc.want || repo.createCalls != 1 {
					t.Fatal("nom valide mal normalisé ou non transmis")
				}
				if utf8.RuneCountInString(repo.name) > 255 {
					t.Fatal("nom trop long transmis")
				}
				return
			}
			if !errors.Is(err, categories.ErrInvalidCategoryName) || got != (categories.Category{}) || repo.createCalls != 0 {
				t.Fatal("nom invalide accepté ou repository appelé")
			}
		})
	}
}

func TestCreateResultContextAndErrors(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	want := categories.Category{ID: 42, Name: "Boissons", Active: false, CreatedAt: now, UpdatedAt: now}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &serviceRepositoryDouble{createResult: want}
	got, err := categories.NewService(repo).Create(ctx, catalogaudience.Individual, " Boissons ", false)
	if err != nil || got != want || repo.ctx != ctx || repo.createCalls != 1 {
		t.Fatal("résultat, active, contexte ou appel Create incorrect")
	}

	for _, cause := range []error{categories.ErrCategoryNameConflict, context.Canceled, errors.New("SENTINEL_PRIVATE_SERVICE_CREATE")} {
		repo := &serviceRepositoryDouble{createErr: cause}
		got, err := categories.NewService(repo).Create(ctx, catalogaudience.Individual, "Valide", true)
		if got != (categories.Category{}) || !errors.Is(err, cause) || repo.createCalls != 1 {
			t.Fatal("erreur Create non préservée")
		}
		if strings.Contains(err.Error(), "SENTINEL_PRIVATE_SERVICE_CREATE") {
			t.Fatal("détail technique Create exposé")
		}
	}
}

func TestServiceList(t *testing.T) {
	want := []categories.Category{{ID: 9, Name: "Inactive", Active: false}, {ID: 2, Name: "Active", Active: true}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &serviceRepositoryDouble{listResult: want}
	got, err := categories.NewService(repo).List(ctx, catalogaudience.Individual)
	if err != nil || !reflect.DeepEqual(got, want) || repo.ctx != ctx || repo.listCalls != 1 {
		t.Fatal("List a filtré, trié ou remplacé son résultat")
	}

	empty := make([]categories.Category, 0)
	repo = &serviceRepositoryDouble{listResult: empty}
	got, err = categories.NewService(repo).List(ctx, catalogaudience.Individual)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("slice vide non nil perdue")
	}

	cause := errors.New("SENTINEL_PRIVATE_SERVICE_LIST")
	repo = &serviceRepositoryDouble{listErr: cause}
	got, err = categories.NewService(repo).List(ctx, catalogaudience.Individual)
	if got != nil || !errors.Is(err, cause) || strings.Contains(err.Error(), cause.Error()) || repo.listCalls != 1 {
		t.Fatal("erreur List mal propagée ou exposée")
	}
}

func TestServiceUpdate(t *testing.T) {
	for _, active := range []bool{true, false} {
		t.Run(map[bool]string{true: "active", false: "inactive"}[active], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			want := categories.Category{ID: -17, Name: "Boissons", Active: active}
			repo := &serviceRepositoryDouble{updateResult: want}
			got, err := categories.NewService(repo).Update(ctx, catalogaudience.Individual, want.ID, "  Boissons  ", active, time.Now())
			if err != nil || got != want || repo.ctx != ctx || repo.id != want.ID || repo.name != "Boissons" || repo.active != active || repo.updateCalls != 1 {
				t.Fatal("Update n'a pas transmis exactement id, nom, active ou contexte")
			}
		})
	}
}

func TestUpdateInvalidNameDoesNotCallRepository(t *testing.T) {
	for _, name := range []string{"", "   ", strings.Repeat("é", 256), string([]byte{0xff})} {
		repo := &serviceRepositoryDouble{}
		got, err := categories.NewService(repo).Update(context.Background(), catalogaudience.Individual, 1, name, true, time.Now())
		if got != (categories.Category{}) || !errors.Is(err, categories.ErrInvalidCategoryName) || repo.updateCalls != 0 {
			t.Fatal("Update invalide a appelé le repository")
		}
	}
}

func TestServiceUpdateErrors(t *testing.T) {
	for _, cause := range []error{categories.ErrCategoryNotFound, categories.ErrCategoryNameConflict, context.Canceled, errors.New("SENTINEL_PRIVATE_SERVICE_UPDATE")} {
		repo := &serviceRepositoryDouble{updateErr: cause}
		got, err := categories.NewService(repo).Update(context.Background(), catalogaudience.Individual, 0, "Valide", false, time.Now())
		if got != (categories.Category{}) || !errors.Is(err, cause) || repo.updateCalls != 1 || repo.id != 0 || repo.active {
			t.Fatal("erreur ou paramètres Update non préservés")
		}
		if strings.Contains(err.Error(), "SENTINEL_PRIVATE_SERVICE_UPDATE") {
			t.Fatal("détail technique Update exposé")
		}
	}
}

func TestServiceDelete(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, cause := range []error{nil, categories.ErrCategoryNotFound, categories.ErrCategoryInUse, context.Canceled, errors.New("SENTINEL_PRIVATE_SERVICE_DELETE")} {
		repo := &serviceRepositoryDouble{deleteErr: cause}
		err := categories.NewService(repo).Delete(ctx, catalogaudience.Individual, -42, time.Now())
		if !errors.Is(err, cause) || repo.ctx != ctx || repo.id != -42 || repo.deleteCalls != 1 {
			t.Fatal("résultat, contexte ou id Delete non préservé")
		}
		if err != nil && strings.Contains(err.Error(), "SENTINEL_PRIVATE_SERVICE_DELETE") {
			t.Fatal("détail technique Delete exposé")
		}
	}
}
