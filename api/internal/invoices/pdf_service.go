package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"foodshop/api/internal/storage"
)

type InvoicePDFReader interface {
	GetByOrderID(context.Context, int64) (Invoice, error)
}

type InvoicePDFRenderer interface {
	Render(context.Context, Invoice) ([]byte, error)
}

type InvoicePDFRepository interface {
	AttachIfAbsent(context.Context, int64, PDFArtifact) (PDFArtifact, bool, error)
}

type InvoiceDocumentStore interface {
	Save(context.Context, io.Reader) (string, error)
	Open(context.Context, string) (storage.OpenedDocument, error)
	Delete(context.Context, string) error
}

type PDFGeneration struct {
	InvoiceNumber string
	Artifact      PDFArtifact
	Created       bool
}

type PDFService struct {
	reader     InvoicePDFReader
	repository InvoicePDFRepository
	renderer   InvoicePDFRenderer
	documents  InvoiceDocumentStore
}

func NewPDFService(reader InvoicePDFReader, repository InvoicePDFRepository, renderer InvoicePDFRenderer, documents InvoiceDocumentStore) *PDFService {
	return &PDFService{reader: reader, repository: repository, renderer: renderer, documents: documents}
}

// Generate réutilise toujours l'artefact officiel déjà attaché ; il ne régénère
// ni ne remplace un PDF historique. Sinon il rend les snapshots Invoice, écrit
// un candidat dans le Storage, puis laisse le verrou DB choisir l'unique gagnant.
func (service *PDFService) Generate(ctx context.Context, orderID int64) (PDFGeneration, error) {
	invoice, err := service.reader.GetByOrderID(ctx, orderID)
	if err != nil {
		return PDFGeneration{}, err
	}
	if invoice.PDF != nil {
		return PDFGeneration{InvoiceNumber: invoice.InvoiceNumber, Artifact: *invoice.PDF}, nil
	}
	templateVersion, err := templateVersionForInvoice(invoice)
	if err != nil {
		return PDFGeneration{}, err
	}
	data, err := service.renderer.Render(ctx, invoice)
	if err != nil {
		return PDFGeneration{}, fmt.Errorf("render invoice PDF: %w", err)
	}
	key, err := service.documents.Save(ctx, bytes.NewReader(data))
	if err != nil {
		return PDFGeneration{}, fmt.Errorf("store invoice PDF: %w", err)
	}
	candidate := PDFArtifact{Path: key, SHA256: sha256.Sum256(data), TemplateVersion: templateVersion}
	// Le fichier ne peut pas partager la transaction PostgreSQL. Une erreur
	// d'attachement ou une course perdue supprime donc immédiatement le candidat ;
	// seul le chemin, le hash et la version du gagnant deviennent autoritaires.
	official, created, err := service.repository.AttachIfAbsent(ctx, orderID, candidate)
	if err != nil {
		_ = service.documents.Delete(context.WithoutCancel(ctx), key)
		return PDFGeneration{}, err
	}
	if !created {
		if deleteErr := service.documents.Delete(context.WithoutCancel(ctx), key); deleteErr != nil {
			return PDFGeneration{}, fmt.Errorf("clean concurrent invoice PDF: %w", deleteErr)
		}
	}
	return PDFGeneration{InvoiceNumber: invoice.InvoiceNumber, Artifact: official, Created: created}, nil
}

func templateVersionForInvoice(invoice Invoice) (string, error) {
	if !validTTCRounding(invoice.TTCRoundingPolicy, invoice.CashRoundingCents) {
		return "", ErrPDFInvariant
	}
	switch invoice.DocumentPolicy {
	case DocumentPolicyStandardV1:
	case DocumentPolicyCompanyPackagingV2:
		if invoice.OrderStatus != "DELIVERED" {
			return "", ErrPDFNotReady
		}
		if len(invoice.PackagingLines) == 0 {
			return "", ErrPDFInvariant
		}
		if err := validatePackagingLines(invoice.PackagingLines); err != nil {
			return "", err
		}
	default:
		return "", ErrPDFInvariant
	}
	return PDFTemplateVersionV7, nil
}

func (service *PDFService) Open(ctx context.Context, orderID int64) (Invoice, storage.OpenedDocument, error) {
	invoice, err := service.reader.GetByOrderID(ctx, orderID)
	if err != nil {
		return Invoice{}, storage.OpenedDocument{}, err
	}
	return service.OpenInvoice(ctx, invoice)
}

// OpenInvoice vérifie un artefact appartenant à une Invoice déjà autorisée.
// La frontière client peut ainsi contrôler l'ownership avant tout accès au
// Storage, sans refaire une lecture Admin non filtrée par l'utilisateur.
func (service *PDFService) OpenInvoice(ctx context.Context, invoice Invoice) (Invoice, storage.OpenedDocument, error) {
	if invoice.PDF == nil {
		return Invoice{}, storage.OpenedDocument{}, ErrPDFNotGenerated
	}
	opened, err := service.documents.Open(ctx, invoice.PDF.Path)
	if err != nil {
		return Invoice{}, storage.OpenedDocument{}, ErrPDFIntegrity
	}
	hasher := sha256.New()
	if _, err = io.Copy(hasher, opened.Content); err != nil || !bytes.Equal(hasher.Sum(nil), invoice.PDF.SHA256[:]) {
		_ = opened.Content.Close()
		return Invoice{}, storage.OpenedDocument{}, ErrPDFIntegrity
	}
	if _, err = opened.Content.Seek(0, io.SeekStart); err != nil {
		_ = opened.Content.Close()
		return Invoice{}, storage.OpenedDocument{}, ErrPDFIntegrity
	}
	return invoice, opened, nil
}

func IsPDFIntegrityError(err error) bool {
	return errors.Is(err, ErrPDFIntegrity) || errors.Is(err, ErrSellerLogoMissing)
}
