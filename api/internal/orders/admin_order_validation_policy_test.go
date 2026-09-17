package orders

import "testing"

func TestInvoiceSourceSelectsDocumentPolicyInputFromOrderOwnership(t *testing.T) {
	companyID := int64(42)
	for _, test := range []struct {
		name         string
		companyID    *int64
		createdBy    int64
		companyOrder bool
	}{
		{name: "Individual", createdBy: 7, companyOrder: false},
		{name: "Company main account", companyID: &companyID, createdBy: 8, companyOrder: true},
		{name: "Employee Company", companyID: &companyID, createdBy: 9, companyOrder: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			order := Order{CompanyID: test.companyID, CreatedByUserID: test.createdBy}
			if got := invoiceSource(order, nil, Totals{}).CompanyOrder; got != test.companyOrder {
				t.Fatalf("CompanyOrder=%v", got)
			}
		})
	}
}

func TestInvoiceSourceCopiesPricingSnapshot(t *testing.T) {
	weight := "1.500"
	source := invoiceSource(Order{}, []OrderItem{{
		PricingModel:    LinePricingModelPackageV2,
		PackageWeightKG: &weight,
	}}, Totals{})
	if len(source.Items) != 1 || source.Items[0].PricingModel != "PACKAGE_V2" ||
		source.Items[0].PackageWeightKG == nil || *source.Items[0].PackageWeightKG != weight {
		t.Fatalf("pricing snapshot not copied: %+v", source.Items)
	}
}
