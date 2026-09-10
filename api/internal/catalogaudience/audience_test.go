package catalogaudience

import (
	"context"
	"errors"
	"testing"

	"foodshop/api/internal/sessions"
)

func TestResolveShopAudience(t *testing.T) {
	companyID := int64(9)
	tests := []struct {
		identity  sessions.Identity
		companyID *int64
		want      Audience
		valid     bool
	}{
		{sessions.Identity{Role: "USER", CustomerType: "INDIVIDUAL"}, nil, Individual, true},
		{sessions.Identity{Role: "USER", CustomerType: "COMPANY"}, nil, Company, true},
		{sessions.Identity{Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, &companyID, Company, true},
		{sessions.Identity{Role: "EMPLOYEE", CustomerType: "INDIVIDUAL"}, nil, "", false},
		{sessions.Identity{Role: "USER", CustomerType: "INDIVIDUAL"}, &companyID, "", false},
		{sessions.Identity{Role: "ADMIN", CustomerType: "INDIVIDUAL"}, nil, "", false},
	}
	for _, test := range tests {
		got, err := Resolve(test.identity, test.companyID)
		if test.valid && (err != nil || got != test.want) {
			t.Fatalf("Resolve(%+v)=%q,%v", test.identity, got, err)
		}
		if !test.valid && !errors.Is(err, ErrInvalidIdentity) {
			t.Fatalf("Resolve(%+v) error=%v", test.identity, err)
		}
	}
}

func TestAudienceContextAndOrderResolution(t *testing.T) {
	if _, ok := FromContext(context.Background()); ok {
		t.Fatal("unexpected audience")
	}
	ctx := WithContext(context.Background(), Company)
	if got, ok := FromContext(ctx); !ok || got != Company {
		t.Fatalf("audience=%q ok=%t", got, ok)
	}
	companyID := int64(1)
	if ForOrder(nil) != Individual || ForOrder(&companyID) != Company {
		t.Fatal("order audience mismatch")
	}
}
