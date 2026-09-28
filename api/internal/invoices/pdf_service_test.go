package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	"foodshop/api/internal/storage"
)

type pdfReaderStub struct{ invoice Invoice }

func (stub pdfReaderStub) GetByOrderID(context.Context, int64) (Invoice, error) {
	return stub.invoice, nil
}

type pdfRendererStub struct {
	data     []byte
	err      error
	calls    int
	invoices []Invoice
	mu       sync.Mutex
}

func (stub *pdfRendererStub) Render(_ context.Context, invoice Invoice) ([]byte, error) {
	stub.mu.Lock()
	defer stub.mu.Unlock()
	stub.calls++
	stub.invoices = append(stub.invoices, invoice)
	return stub.data, stub.err
}

type pdfRepositoryStub struct {
	mu       sync.Mutex
	artifact *PDFArtifact
	err      error
}

func (stub *pdfRepositoryStub) AttachIfAbsent(_ context.Context, _ int64, candidate PDFArtifact) (PDFArtifact, bool, error) {
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if stub.err != nil {
		return PDFArtifact{}, false, stub.err
	}
	if stub.artifact != nil {
		return *stub.artifact, false, nil
	}
	stub.artifact = &candidate
	return candidate, true, nil
}

type pdfDocumentStoreStub struct {
	mu      sync.Mutex
	files   map[string][]byte
	next    int
	saveErr error
}

func (stub *pdfDocumentStoreStub) Save(_ context.Context, source io.Reader) (string, error) {
	if stub.saveErr != nil {
		return "", stub.saveErr
	}
	data, err := io.ReadAll(source)
	if err != nil {
		return "", err
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	stub.next++
	key := fmt.Sprintf("invoices/%d.pdf", stub.next)
	stub.files[key] = data
	return key, nil
}

func (stub *pdfDocumentStoreStub) Open(_ context.Context, key string) (storage.OpenedDocument, error) {
	stub.mu.Lock()
	defer stub.mu.Unlock()
	data, ok := stub.files[key]
	if !ok {
		return storage.OpenedDocument{}, errors.New("missing")
	}
	copyData := append([]byte(nil), data...)
	return storage.OpenedDocument{Content: &rendererReadSeekCloser{Reader: bytes.NewReader(copyData)}, Size: int64(len(copyData))}, nil
}

func (stub *pdfDocumentStoreStub) Delete(_ context.Context, key string) error {
	stub.mu.Lock()
	defer stub.mu.Unlock()
	delete(stub.files, key)
	return nil
}

// Les fakes de stockage et de repository simulent la course entre plusieurs PDF candidats : un seul
// artefact devient officiel et tout candidat perdant ou non attaché est supprimé.
func TestPDFServiceGeneratesPersistsAndReturnsExistingArtifact(t *testing.T) {
	data := []byte("%PDF official")
	renderer := &pdfRendererStub{data: data}
	repository := &pdfRepositoryStub{}
	documents := &pdfDocumentStoreStub{files: make(map[string][]byte)}
	invoice := rendererInvoice(1)
	invoice.CreditAppliedCents, invoice.AmountDueCents = "103", "6979"
	service := NewPDFService(pdfReaderStub{invoice: invoice}, repository, renderer, documents)
	first, err := service.Generate(context.Background(), 7)
	if err != nil || !first.Created || first.Artifact.TemplateVersion != PDFTemplateVersionV7 || first.Artifact.SHA256 != sha256Bytes(data) {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	if len(renderer.invoices) != 1 || renderer.invoices[0].CreditAppliedCents != "103" || renderer.invoices[0].AmountDueCents != "6979" {
		t.Fatalf("renderer did not receive persisted settlement totals: %+v", renderer.invoices)
	}
	existingInvoice := rendererInvoice(1)
	existingInvoice.PDF = &first.Artifact
	service.reader = pdfReaderStub{invoice: existingInvoice}
	second, err := service.Generate(context.Background(), 7)
	if err != nil || second.Created || second.Artifact != first.Artifact || renderer.calls != 1 {
		t.Fatalf("second=%#v calls=%d err=%v", second, renderer.calls, err)
	}
}

func TestPDFServiceConcurrentGenerationKeepsOneFile(t *testing.T) {
	renderer := &pdfRendererStub{data: []byte("%PDF concurrent")}
	repository := &pdfRepositoryStub{}
	documents := &pdfDocumentStoreStub{files: make(map[string][]byte)}
	invoice := rendererInvoice(1)
	invoice.TTCRoundingPolicy = "CASH_0_05"
	invoice.CashRoundingCents = "2"
	service := NewPDFService(pdfReaderStub{invoice: invoice}, repository, renderer, documents)
	results := make(chan PDFGeneration, 2)
	errorsChannel := make(chan error, 2)
	var wait sync.WaitGroup
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			result, err := service.Generate(context.Background(), 7)
			results <- result
			errorsChannel <- err
		}()
	}
	wait.Wait()
	close(results)
	close(errorsChannel)
	created := 0
	for result := range results {
		if result.Created {
			created++
		}
		if result.Artifact.TemplateVersion != PDFTemplateVersionV7 {
			t.Fatalf("template=%s", result.Artifact.TemplateVersion)
		}
	}
	for err := range errorsChannel {
		if err != nil {
			t.Fatal(err)
		}
	}
	documents.mu.Lock()
	fileCount := len(documents.files)
	documents.mu.Unlock()
	if created != 1 || fileCount != 1 {
		t.Fatalf("created=%d files=%d", created, fileCount)
	}
}

func TestPDFServiceCompanyPackagingReadinessAndTemplate(t *testing.T) {
	for _, status := range []string{"VALIDATED", "PREPARATION", "DELIVERY"} {
		t.Run(status, func(t *testing.T) {
			invoice := companyPackagingInvoice(status)
			renderer := &pdfRendererStub{data: []byte("%PDF v2")}
			service := NewPDFService(pdfReaderStub{invoice: invoice}, &pdfRepositoryStub{}, renderer,
				&pdfDocumentStoreStub{files: make(map[string][]byte)})
			if _, err := service.Generate(context.Background(), 7); !errors.Is(err, ErrPDFNotReady) {
				t.Fatalf("status=%s err=%v", status, err)
			}
			if renderer.calls != 0 {
				t.Fatalf("status=%s renderer calls=%d", status, renderer.calls)
			}
		})
	}

	invoice := companyPackagingInvoice("DELIVERED")
	renderer := &pdfRendererStub{data: []byte("%PDF v2")}
	repository := &pdfRepositoryStub{}
	service := NewPDFService(pdfReaderStub{invoice: invoice}, repository, renderer,
		&pdfDocumentStoreStub{files: make(map[string][]byte)})
	result, err := service.Generate(context.Background(), 7)
	if err != nil || result.Artifact.TemplateVersion != PDFTemplateVersionV7 || !result.Created {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestPDFServiceCashRoundedInvoicesUseCreditSettlementV4Template(t *testing.T) {
	for _, test := range []struct {
		name    string
		invoice Invoice
		delta   string
	}{
		{name: "standard positive", invoice: rendererInvoice(1), delta: "2"},
		{name: "standard negative", invoice: rendererInvoice(1), delta: "-2"},
		{name: "standard zero", invoice: rendererInvoice(1), delta: "0"},
		{name: "company packaging positive", invoice: companyPackagingInvoice("DELIVERED"), delta: "2"},
		{name: "company packaging negative", invoice: companyPackagingInvoice("DELIVERED"), delta: "-2"},
		{name: "company packaging zero", invoice: companyPackagingInvoice("DELIVERED"), delta: "0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			invoice := test.invoice
			invoice.TTCRoundingPolicy = "CASH_0_05"
			invoice.CashRoundingCents = test.delta
			service := NewPDFService(pdfReaderStub{invoice: invoice}, &pdfRepositoryStub{}, &pdfRendererStub{data: []byte("%PDF v3")},
				&pdfDocumentStoreStub{files: make(map[string][]byte)})
			result, err := service.Generate(context.Background(), 7)
			if err != nil || !result.Created || result.Artifact.TemplateVersion != PDFTemplateVersionV7 {
				t.Fatalf("result=%+v err=%v", result, err)
			}
		})
	}
}

func TestPDFServiceExistingHistoricalArtifactIsNeverReplacedAfterV4Introduction(t *testing.T) {
	invoice := rendererInvoice(1)
	invoice.TTCRoundingPolicy = "CASH_0_05"
	invoice.CashRoundingCents = "2"
	artifact := PDFArtifact{Path: "invoices/existing-v1.pdf", SHA256: sha256Bytes([]byte("%PDF existing")), TemplateVersion: PDFTemplateVersionV1}
	invoice.PDF = &artifact
	renderer := &pdfRendererStub{}
	service := NewPDFService(pdfReaderStub{invoice: invoice}, &pdfRepositoryStub{}, renderer,
		&pdfDocumentStoreStub{files: make(map[string][]byte)})
	result, err := service.Generate(context.Background(), 7)
	if err != nil || result.Created || result.Artifact != artifact || renderer.calls != 0 {
		t.Fatalf("result=%+v calls=%d err=%v", result, renderer.calls, err)
	}
}

func TestPDFServiceCompanyPackagingNeverFallsBackWithoutSnapshot(t *testing.T) {
	invoice := companyPackagingInvoice("DELIVERED")
	invoice.PackagingLines = nil
	renderer := &pdfRendererStub{data: []byte("%PDF forbidden fallback")}
	service := NewPDFService(pdfReaderStub{invoice: invoice}, &pdfRepositoryStub{}, renderer,
		&pdfDocumentStoreStub{files: make(map[string][]byte)})
	if _, err := service.Generate(context.Background(), 7); !errors.Is(err, ErrPDFInvariant) {
		t.Fatalf("err=%v", err)
	}
	if renderer.calls != 0 {
		t.Fatalf("renderer calls=%d", renderer.calls)
	}
}

func TestPDFServiceExistingCompanyPackagingArtifactWinsOverReadiness(t *testing.T) {
	invoice := companyPackagingInvoice("VALIDATED")
	artifact := PDFArtifact{Path: "invoices/existing-v2.pdf", SHA256: sha256Bytes([]byte("%PDF existing")), TemplateVersion: PDFTemplateVersionV2}
	invoice.PDF = &artifact
	renderer := &pdfRendererStub{}
	service := NewPDFService(pdfReaderStub{invoice: invoice}, &pdfRepositoryStub{}, renderer,
		&pdfDocumentStoreStub{files: make(map[string][]byte)})
	result, err := service.Generate(context.Background(), 7)
	if err != nil || result.Created || result.Artifact != artifact || renderer.calls != 0 {
		t.Fatalf("result=%+v calls=%d err=%v", result, renderer.calls, err)
	}
}

func TestPDFServiceConcurrentCompanyPackagingGenerationKeepsOneV4File(t *testing.T) {
	renderer := &pdfRendererStub{data: []byte("%PDF concurrent v2")}
	repository := &pdfRepositoryStub{}
	documents := &pdfDocumentStoreStub{files: make(map[string][]byte)}
	service := NewPDFService(pdfReaderStub{invoice: companyPackagingInvoice("DELIVERED")}, repository, renderer, documents)
	var wait sync.WaitGroup
	results := make(chan PDFGeneration, 2)
	errorsChannel := make(chan error, 2)
	for range 2 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			result, err := service.Generate(context.Background(), 7)
			results <- result
			errorsChannel <- err
		}()
	}
	wait.Wait()
	close(results)
	close(errorsChannel)
	created := 0
	for result := range results {
		if result.Created {
			created++
		}
		if result.Artifact.TemplateVersion != PDFTemplateVersionV7 {
			t.Fatalf("template=%s", result.Artifact.TemplateVersion)
		}
	}
	for err := range errorsChannel {
		if err != nil {
			t.Fatal(err)
		}
	}
	documents.mu.Lock()
	fileCount := len(documents.files)
	documents.mu.Unlock()
	if created != 1 || fileCount != 1 {
		t.Fatalf("created=%d files=%d", created, fileCount)
	}
}

func TestPDFServiceCleansFileAfterRepositoryFailure(t *testing.T) {
	documents := &pdfDocumentStoreStub{files: make(map[string][]byte)}
	service := NewPDFService(pdfReaderStub{invoice: rendererInvoice(1)}, &pdfRepositoryStub{err: errors.New("db")},
		&pdfRendererStub{data: []byte("%PDF cleanup")}, documents)
	if _, err := service.Generate(context.Background(), 7); err == nil {
		t.Fatal("échec DB attendu")
	}
	documents.mu.Lock()
	defer documents.mu.Unlock()
	if len(documents.files) != 0 {
		t.Fatalf("fichier orphelin: %d", len(documents.files))
	}
}

func TestPDFServiceStorageFailureLeavesRepositoryUntouched(t *testing.T) {
	repository := &pdfRepositoryStub{}
	documents := &pdfDocumentStoreStub{files: make(map[string][]byte), saveErr: errors.New("storage")}
	service := NewPDFService(pdfReaderStub{invoice: rendererInvoice(1)}, repository,
		&pdfRendererStub{data: []byte("%PDF not stored")}, documents)
	if _, err := service.Generate(context.Background(), 7); err == nil {
		t.Fatal("échec storage attendu")
	}
	if repository.artifact != nil || len(documents.files) != 0 {
		t.Fatal("la persistance ne doit pas être appelée après un échec storage")
	}
}

func TestPDFServiceOpenRejectsAlteredFile(t *testing.T) {
	data := []byte("%PDF original")
	artifact := PDFArtifact{Path: "invoices/1.pdf", SHA256: sha256Bytes(data), TemplateVersion: PDFTemplateVersion}
	invoice := rendererInvoice(1)
	invoice.PDF = &artifact
	documents := &pdfDocumentStoreStub{files: map[string][]byte{artifact.Path: []byte("%PDF altered")}}
	service := NewPDFService(pdfReaderStub{invoice: invoice}, &pdfRepositoryStub{}, &pdfRendererStub{}, documents)
	if _, _, err := service.Open(context.Background(), 7); !errors.Is(err, ErrPDFIntegrity) {
		t.Fatalf("altération non refusée: %v", err)
	}
	documents.files[artifact.Path] = data
	_, opened, err := service.Open(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	_ = opened.Content.Close()
}

func sha256Bytes(data []byte) [32]byte {
	return sha256.Sum256(data)
}

func companyPackagingInvoice(status string) Invoice {
	invoice := rendererInvoice(1)
	invoice.OrderStatus = status
	invoice.DocumentPolicy = DocumentPolicyCompanyPackagingV2
	invoice.PackagingLines = []InvoicePackagingLine{
		{PackagingTypeID: 1, Name: "IFCO", UnitValueCents: 2500, SortOrder: 10, DeliveredQuantity: 14, ReturnedQuantity: 17},
		{PackagingTypeID: 2, Name: "G1", UnitValueCents: 1500, SortOrder: 20},
		{PackagingTypeID: 3, Name: "Palette", UnitValueCents: 8000, SortOrder: 30, DeliveredQuantity: 1, ReturnedQuantity: 1},
		{PackagingTypeID: 4, Name: "Palox", UnitValueCents: 12000, SortOrder: 40},
	}
	return invoice
}
