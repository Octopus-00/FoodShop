package main

import (
	"strings"
	"testing"
)

func TestExecutionSecret(t *testing.T) {
	tests := []struct {
		name      string
		allowSeed string
		password  string
		want      string
		wantError string
	}{
		{name: "opt-in absent", password: "local secret", wantError: allowSeedEnvironment},
		{name: "opt-in differs", allowSeed: "true", password: "local secret", wantError: allowSeedEnvironment},
		{name: "password absent", allowSeed: "1", wantError: passwordEnvironment},
		{name: "accepted", allowSeed: "1", password: "local secret", want: "local secret"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := executionSecret(test.allowSeed, test.password)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("executionSecret() error = %v, want reference to %s", err, test.wantError)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("executionSecret() = (%q, %v), want accepted secret", got, err)
			}
		})
	}
}

func TestIndividualAccountSpecHasCompleteFictitiousAddress(t *testing.T) {
	spec := individualAccountSpec()
	if spec.email != individualEmail || spec.role != "USER" || spec.customerType != "INDIVIDUAL" || spec.address == nil {
		t.Fatalf("individual fixture identity or address is incomplete: %+v", spec)
	}
	for name, value := range map[string]string{
		"address": spec.address.address, "postal_code": spec.address.postalCode,
		"locality": spec.address.locality, "country": spec.address.country,
	} {
		if strings.TrimSpace(value) == "" {
			t.Fatalf("individual fixture %s is blank", name)
		}
	}
}

func TestFixtureAddressEvolution(t *testing.T) {
	expected := individualAccountSpec().address
	matching := addressPointers(*expected)
	different := addressPointers(*expected)
	*different[0] = "Autre adresse fictive"
	partial := addressPointers(*expected)
	partial[2] = nil

	tests := []struct {
		name         string
		actual       [4]*string
		wantComplete bool
		wantError    bool
	}{
		{name: "existing fixture without address", wantComplete: true},
		{name: "existing coherent fixture", actual: matching},
		{name: "existing different address", actual: different, wantError: true},
		{name: "existing partial address", actual: partial, wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			complete, err := fixtureAddressNeedsCompletion(expected, test.actual)
			if complete != test.wantComplete || (err != nil) != test.wantError {
				t.Fatalf("fixtureAddressNeedsCompletion() = (%v, %v)", complete, err)
			}
		})
	}
}

func TestAccountWithoutExpectedAddressRemainsUnchanged(t *testing.T) {
	actual := addressPointers(fixtureAddress{
		address: "Preserved", postalCode: "1234", locality: "Somewhere", country: "Test",
	})
	complete, err := fixtureAddressNeedsCompletion(nil, actual)
	if err != nil || complete {
		t.Fatalf("address without fixture expectation changed: (%v, %v)", complete, err)
	}
}

func addressPointers(address fixtureAddress) [4]*string {
	values := [4]string{address.address, address.postalCode, address.locality, address.country}
	return [4]*string{&values[0], &values[1], &values[2], &values[3]}
}
