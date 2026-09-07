package invoices

import (
	"bytes"
	"testing"
)

func TestMapPDFArtifactAcceptsAbsentAndCompleteStates(t *testing.T) {
	var invoice Invoice
	if err := mapPDFArtifact(&invoice, nil, nil, nil); err != nil || invoice.PDF != nil {
		t.Fatalf("artefact absent incorrect: %#v %v", invoice.PDF, err)
	}

	path, version := "invoices/opaque.pdf", "invoice-v1"
	hash := bytes.Repeat([]byte{7}, 32)
	if err := mapPDFArtifact(&invoice, &path, hash, &version); err != nil {
		t.Fatal(err)
	}
	if invoice.PDF == nil || invoice.PDF.Path != path || invoice.PDF.TemplateVersion != version ||
		!bytes.Equal(invoice.PDF.SHA256[:], hash) {
		t.Fatalf("artefact complet incorrect: %#v", invoice.PDF)
	}
}

func TestMapPDFArtifactRejectsPartialOrInvalidStates(t *testing.T) {
	path, version := "invoices/opaque.pdf", "invoice-v1"
	empty, spaces := "", "   "
	validHash := bytes.Repeat([]byte{7}, 32)
	tests := []struct {
		name    string
		path    *string
		hash    []byte
		version *string
	}{
		{"path only", &path, nil, nil},
		{"hash only", nil, validHash, nil},
		{"version only", nil, nil, &version},
		{"short hash", &path, bytes.Repeat([]byte{7}, 31), &version},
		{"long hash", &path, bytes.Repeat([]byte{7}, 33), &version},
		{"empty path", &empty, validHash, &version},
		{"space path", &spaces, validHash, &version},
		{"empty version", &path, validHash, &empty},
		{"space version", &path, validHash, &spaces},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := mapPDFArtifact(&Invoice{}, test.path, test.hash, test.version); err == nil {
				t.Fatal("état PDF incohérent accepté")
			}
		})
	}
}
