package invoices

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math/big"
	"strconv"
	"strings"

	"github.com/signintech/gopdf"
)

const (
	PDFTemplateVersion   = "invoice-v1"
	PDFTemplateVersionV1 = PDFTemplateVersion
	PDFTemplateVersionV2 = "invoice-v2"
	PDFTemplateVersionV3 = "invoice-v3"
	PDFTemplateVersionV4 = "invoice-v4"
	PDFTemplateVersionV5 = "invoice-v5"
	PDFTemplateVersionV6 = "invoice-v6"
	PDFTemplateVersionV7 = "invoice-v7"
)

//go:embed assets/fonts/NotoSans-Regular.ttf
var notoSansRegular []byte

//go:embed assets/fonts/NotoSans-Bold.ttf
var notoSansBold []byte

type PDFRenderer struct{ logos LogoStore }

func NewPDFRenderer(logos LogoStore) *PDFRenderer { return &PDFRenderer{logos: logos} }

// Render transforme uniquement l'agrégat Invoice déjà persisté en document :
// snapshots vendeur/client, lignes, TVA, règlements et consignes. Il ne relit
// aucune donnée métier courante ; gopdf reçoit les fontes embarquées et, si le
// snapshot en prévoit un, le logo vérifié par sa clé et son SHA-256 historiques.
func (renderer *PDFRenderer) Render(ctx context.Context, invoice Invoice) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := templateVersionForInvoice(invoice); err != nil {
		return nil, err
	}
	logo, logoWidth, logoHeight, err := renderer.logo(ctx, invoice.Seller)
	if err != nil {
		return nil, err
	}
	draft, err := layoutInvoicePDF(invoice, logo, logoWidth, logoHeight, 0)
	if err != nil {
		return nil, err
	}
	pages := draft.GetNumberOfPages()
	pdf, err := layoutInvoicePDF(invoice, logo, logoWidth, logoHeight, pages)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	if _, err = pdf.WriteTo(&output); err != nil {
		return nil, fmt.Errorf("write PDF: %w", err)
	}
	if !bytes.HasPrefix(output.Bytes(), []byte("%PDF")) {
		return nil, errors.New("renderer produced an invalid PDF")
	}
	return output.Bytes(), nil
}

func layoutInvoicePDF(invoice Invoice, logoData []byte, logoWidth, logoHeight float64, totalPages int) (*gopdf.GoPdf, error) {
	pdf := &gopdf.GoPdf{}
	var err error
	pdf.Start(gopdf.Config{Unit: gopdf.UnitPT, PageSize: *gopdf.PageSizeA4})
	if err = pdf.AddTTFFontData("noto", notoSansRegular); err != nil {
		return nil, fmt.Errorf("load regular PDF font: %w", err)
	}
	if err = pdf.AddTTFFontData("noto-bold", notoSansBold); err != nil {
		return nil, fmt.Errorf("load bold PDF font: %w", err)
	}
	pdf.SetStrokeColor(180, 185, 190)
	pdf.SetLineWidth(0.5)
	var footerErr error
	pageNumber := 0
	if totalPages > 0 {
		pdf.AddFooter(func() {
			pageNumber++
			if footerErr == nil {
				footerErr = drawFooter(pdf, invoice.Seller, pageNumber, totalPages)
			}
		})
	}
	pdf.AddPage()
	var logo gopdf.ImageHolder
	if len(logoData) > 0 {
		logo, err = gopdf.ImageHolderByBytes(logoData)
		if err != nil {
			return nil, ErrSellerLogoMissing
		}
	}
	if err = drawInvoiceHeader(pdf, invoice, logo, logoWidth, logoHeight); err != nil {
		return nil, err
	}
	y := 232.0
	if err = drawTableHeader(pdf, y); err != nil {
		return nil, err
	}
	y += 22
	for _, item := range invoice.Items {
		if err = setFont(pdf, "noto", 8.5); err != nil {
			return nil, err
		}
		referenceLines, splitErr := pdf.SplitTextWithWordWrap(item.ProductReference, 67)
		if splitErr != nil {
			return nil, splitErr
		}
		display, displayErr := invoiceItemPDFDisplay(item)
		if displayErr != nil {
			return nil, displayErr
		}
		productLines, splitErr := pdf.SplitTextWithWordWrap(item.ProductName, 172)
		if splitErr != nil {
			return nil, splitErr
		}
		productLines = append(productLines, display.details...)
		lineCount := max(1, len(referenceLines), len(productLines))
		rowHeight := 8 + float64(lineCount)*11
		if y+rowHeight > 782 {
			pdf.AddPage()
			y = 44
			if err = drawTableHeader(pdf, y); err != nil {
				return nil, err
			}
			y += 22
		}
		if err = drawItemRow(pdf, y, rowHeight, item, display, referenceLines, productLines); err != nil {
			return nil, err
		}
		y += rowHeight
	}
	if invoice.DocumentPolicy == DocumentPolicyCompanyPackagingV2 {
		y, err = drawPackaging(pdf, y, invoice.PackagingLines)
		if err != nil {
			return nil, err
		}
	}
	blockHeight := invoiceTotalsBlockHeight(invoice)
	if y+blockHeight > 782 {
		pdf.AddPage()
		y = 52
	} else {
		y += 18
	}
	if err = drawVATAndTotals(pdf, y, invoice); err != nil {
		return nil, err
	}
	if footerErr != nil {
		return nil, footerErr
	}
	return pdf, nil
}

func (renderer *PDFRenderer) logo(ctx context.Context, seller SellerSnapshot) ([]byte, float64, float64, error) {
	if seller.LogoPath == nil && seller.LogoSHA256 == nil {
		return nil, 0, 0, nil
	}
	if seller.LogoPath == nil || seller.LogoSHA256 == nil || renderer.logos == nil {
		return nil, 0, 0, ErrSellerLogoMissing
	}
	opened, err := renderer.logos.Open(ctx, *seller.LogoPath)
	if err != nil {
		return nil, 0, 0, ErrSellerLogoMissing
	}
	defer opened.Content.Close()
	if opened.Size <= 0 || opened.Size > 5*1024*1024 {
		return nil, 0, 0, ErrSellerLogoMissing
	}
	data, err := io.ReadAll(io.LimitReader(opened.Content, 5*1024*1024+1))
	if err != nil || sha256.Sum256(data) != *seller.LogoSHA256 {
		return nil, 0, 0, ErrSellerLogoMissing
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return nil, 0, 0, ErrSellerLogoMissing
	}
	_, err = gopdf.ImageHolderByBytes(data)
	if err != nil {
		return nil, 0, 0, ErrSellerLogoMissing
	}
	width, height := 90.0, 38.0
	ratio := float64(config.Width) / float64(config.Height)
	if width/height > ratio {
		width = height * ratio
	} else {
		height = width / ratio
	}
	return data, width, height, nil
}

func drawInvoiceHeader(pdf *gopdf.GoPdf, invoice Invoice, logo gopdf.ImageHolder, logoWidth, logoHeight float64) error {
	const left, right = 42.0, 326.0
	if logo != nil {
		if err := pdf.ImageByHolder(logo, left, 38, &gopdf.Rect{W: logoWidth, H: logoHeight}); err != nil {
			return fmt.Errorf("draw invoice logo: %w", err)
		}
	}
	y := 38.0
	if logo != nil {
		y = 82
	}
	if err := text(pdf, left, y, 240, 14, "noto-bold", 11, invoice.Seller.LegalName, gopdf.Left); err != nil {
		return err
	}
	y += 16
	for _, value := range []string{invoice.Seller.Address, invoice.Seller.PostalCode + " " + invoice.Seller.Locality, invoice.Seller.Country} {
		if err := text(pdf, left, y, 240, 13, "noto", 9, value, gopdf.Left); err != nil {
			return err
		}
		y += 13
	}
	if invoice.Seller.UID != nil {
		if err := text(pdf, left, y, 240, 13, "noto", 9, "IDE : "+*invoice.Seller.UID, gopdf.Left); err != nil {
			return err
		}
		y += 13
	}
	if invoice.Seller.VATNumber != nil {
		if err := text(pdf, left, y, 240, 13, "noto", 9, "N° TVA : "+*invoice.Seller.VATNumber, gopdf.Left); err != nil {
			return err
		}
		y += 13
	}
	if err := text(pdf, left, y, 240, 13, "noto", 9, invoice.Seller.Email, gopdf.Left); err != nil {
		return err
	}
	if err := text(pdf, left, y+13, 240, 13, "noto", 9, invoice.Seller.Phone, gopdf.Left); err != nil {
		return err
	}
	if err := text(pdf, right, 40, 225, 16, "noto-bold", 10, "ADRESSE DE LIVRAISON", gopdf.Left); err != nil {
		return err
	}
	customer := ""
	if invoice.CustomerName != nil {
		customer = *invoice.CustomerName
	}
	lines := []string{customer, invoice.BillingAddress, invoice.BillingPostalCode + " " + invoice.BillingLocality, invoice.BillingCountry}
	addressY := 62.0
	for _, value := range lines {
		wrapped, err := wrappedText(pdf, right, addressY, 225, "noto", 9, value)
		if err != nil {
			return err
		}
		addressY += wrapped
	}
	if err := text(pdf, left, 176, 511, 28, "noto-bold", 20, "FACTURE", gopdf.Left); err != nil {
		return err
	}
	if err := text(pdf, left, 204, 220, 15, "noto", 9, "N° : "+invoice.InvoiceNumber, gopdf.Left); err != nil {
		return err
	}
	if err := text(pdf, 262, 204, 120, 15, "noto", 9, "Date : "+invoice.InvoiceDate.Format("02.01.2006"), gopdf.Left); err != nil {
		return err
	}
	return text(pdf, 404, 204, 150, 15, "noto", 9, "Commande : "+invoice.OrderNumber, gopdf.Left)
}

var tableColumns = []struct {
	name  string
	width float64
	align int
}{{"Référence", 75, gopdf.Left}, {"Produit", 180, gopdf.Left}, {"Quantité", 62, gopdf.Right}, {"Prix HT", 65, gopdf.Right}, {"TVA", 51, gopdf.Right}, {"Montant HT", 78, gopdf.Right}}

func drawTableHeader(pdf *gopdf.GoPdf, y float64) error {
	x := 42.0
	if err := setFont(pdf, "noto-bold", 8); err != nil {
		return err
	}
	for _, column := range tableColumns {
		pdf.SetFillColor(235, 238, 240)
		pdf.RectFromUpperLeftWithStyle(x, y, column.width, 22, "DF")
		pdf.SetFillColor(20, 24, 22)
		pdf.SetXY(x+4, y+5)
		if err := pdf.CellWithOption(&gopdf.Rect{W: column.width - 8, H: 12}, column.name, gopdf.CellOption{Align: column.align | gopdf.Middle}); err != nil {
			return err
		}
		x += column.width
	}
	return nil
}

func drawItemRow(pdf *gopdf.GoPdf, y, height float64, item Item, display invoiceItemDisplay, referenceLines, productLines []string) error {
	values := [][]string{referenceLines, productLines, {display.quantity},
		{display.price}, {formatVAT(item.VATRate)}, {formatMoney(item.TotalHTCents)}}
	x := 42.0
	for index, column := range tableColumns {
		if err := pdf.Rectangle(x, y, x+column.width, y+height, "D", 0, 0); err != nil {
			return err
		}
		lines := values[index]
		if len(lines) == 0 {
			lines = []string{""}
		}
		for lineIndex, value := range lines {
			if err := text(pdf, x+4, y+5+float64(lineIndex)*11, column.width-8, 11, "noto", 8.5, value, column.align); err != nil {
				return err
			}
		}
		x += column.width
	}
	return nil
}

type invoiceItemDisplay struct {
	quantity string
	price    string
	details  []string
}

func invoiceItemPDFDisplay(item Item) (invoiceItemDisplay, error) {
	quantity := formatQuantity(item.Quantity)
	if item.PricingModel == "LEGACY" {
		return invoiceItemDisplay{quantity: quantity + " " + strings.ToLower(item.ProductUnit), price: formatMoney(item.UnitPriceCents)}, nil
	}
	if item.PricingModel != "PACKAGE_V2" || !isPositiveIntegerDecimal(item.Quantity) {
		return invoiceItemDisplay{}, ErrPDFInvariant
	}
	unit := map[string]string{"KG": "kg", "PIECE": "pièce", "COLIS": "colis", "BOUTEILLE": "bouteille"}[item.ProductUnit]
	if unit == "" {
		return invoiceItemDisplay{}, ErrPDFInvariant
	}
	display := invoiceItemDisplay{quantity: quantity, price: formatMoney(item.UnitPriceCents) + "/" + unit}
	if item.ProductUnit != "KG" {
		if item.PackageWeightKG != nil {
			return invoiceItemDisplay{}, ErrPDFInvariant
		}
		return display, nil
	}
	if item.PackageWeightKG == nil {
		return invoiceItemDisplay{}, ErrPDFInvariant
	}
	weight, ok := decimalMilliUnits(*item.PackageWeightKG)
	if !ok || weight.Sign() <= 0 {
		return invoiceItemDisplay{}, ErrPDFInvariant
	}
	count, ok := decimalMilliUnits(item.Quantity)
	if !ok {
		return invoiceItemDisplay{}, ErrPDFInvariant
	}
	total := new(big.Int).Mul(count, weight)
	total.Quo(total, big.NewInt(1000))
	display.details = []string{"Poids : " + formatMilliUnits(weight) + " kg", "Poids total : " + formatMilliUnits(total) + " kg"}
	return display, nil
}

func isPositiveIntegerDecimal(value string) bool {
	parts := strings.SplitN(value, ".", 2)
	whole, ok := new(big.Int).SetString(parts[0], 10)
	if !ok || whole.Sign() <= 0 {
		return false
	}
	return len(parts) == 1 || strings.Trim(parts[1], "0") == ""
}

func decimalMilliUnits(value string) (*big.Int, bool) {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) == 0 || parts[0] == "" {
		return nil, false
	}
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if len(fraction) > 3 {
		return nil, false
	}
	for len(fraction) < 3 {
		fraction += "0"
	}
	result, ok := new(big.Int).SetString(parts[0]+fraction, 10)
	return result, ok
}

func formatMilliUnits(value *big.Int) string {
	whole, fraction := new(big.Int), new(big.Int)
	whole.QuoRem(new(big.Int).Set(value), big.NewInt(1000), fraction)
	fractionText := strings.TrimRight(fmt.Sprintf("%03d", fraction.Int64()), "0")
	if fractionText == "" {
		return whole.String()
	}
	return whole.String() + "." + fractionText
}

var packagingColumns = []struct {
	name  string
	width float64
	align int
}{{"Emballage", 280, gopdf.Left}, {"Statut", 120, gopdf.Left}, {"Quantité", 111, gopdf.Center}}

type packagingPDFRow struct {
	name     string
	status   string
	quantity int64
}

func packagingPDFRows(lines []InvoicePackagingLine) []packagingPDFRow {
	rows := make([]packagingPDFRow, 0, len(lines)*2)
	for _, line := range lines {
		if line.DeliveredQuantity > 0 {
			rows = append(rows, packagingPDFRow{name: line.Name, status: "Livré", quantity: line.DeliveredQuantity})
		}
		if line.ReturnedQuantity > 0 {
			rows = append(rows, packagingPDFRow{name: line.Name, status: "Retour", quantity: line.ReturnedQuantity})
		}
	}
	return rows
}

func drawPackaging(pdf *gopdf.GoPdf, y float64, lines []InvoicePackagingLine) (float64, error) {
	if len(lines) == 0 || validatePackagingLines(lines) != nil {
		return 0, ErrPDFInvariant
	}
	rows := packagingPDFRows(lines)
	if len(rows) == 0 {
		return y, nil
	}
	if y+62 > 782 {
		pdf.AddPage()
		y = 52
	} else {
		y += 18
	}
	if err := text(pdf, 42, y, 511, 18, "noto-bold", 11, "Emballages consignés", gopdf.Left); err != nil {
		return 0, err
	}
	y += 24
	if err := drawPackagingHeader(pdf, y); err != nil {
		return 0, err
	}
	y += 20
	for _, row := range rows {
		if err := setFont(pdf, "noto", 8.5); err != nil {
			return 0, err
		}
		nameLines, err := pdf.SplitTextWithWordWrap(row.name, packagingColumns[0].width-8)
		if err != nil {
			return 0, err
		}
		rowHeight := 8 + float64(max(1, len(nameLines)))*11
		if y+rowHeight > 782 {
			pdf.AddPage()
			y = 52
			if err = text(pdf, 42, y, 511, 18, "noto-bold", 11, "Emballages consignés", gopdf.Left); err != nil {
				return 0, err
			}
			y += 24
			if err = drawPackagingHeader(pdf, y); err != nil {
				return 0, err
			}
			y += 20
		}
		if err = drawPackagingRow(pdf, y, rowHeight, row, nameLines); err != nil {
			return 0, err
		}
		y += rowHeight
	}
	return y + 12, nil
}

func drawPackagingHeader(pdf *gopdf.GoPdf, y float64) error {
	x := 42.0
	if err := setFont(pdf, "noto-bold", 8); err != nil {
		return err
	}
	for _, column := range packagingColumns {
		pdf.SetFillColor(235, 238, 240)
		pdf.RectFromUpperLeftWithStyle(x, y, column.width, 20, "DF")
		pdf.SetFillColor(20, 24, 22)
		pdf.SetXY(x+4, y+4)
		if err := pdf.CellWithOption(&gopdf.Rect{W: column.width - 8, H: 12}, column.name,
			gopdf.CellOption{Align: column.align | gopdf.Middle}); err != nil {
			return err
		}
		x += column.width
	}
	return nil
}

func drawPackagingRow(pdf *gopdf.GoPdf, y, height float64, row packagingPDFRow, nameLines []string) error {
	values := [][]string{nameLines, {row.status}, {strconv.FormatInt(row.quantity, 10)}}
	x := 42.0
	for index, column := range packagingColumns {
		if err := pdf.Rectangle(x, y, x+column.width, y+height, "D", 0, 0); err != nil {
			return err
		}
		for lineIndex, value := range values[index] {
			if err := text(pdf, x+4, y+5+float64(lineIndex)*11, column.width-8, 11, "noto", 8.5, value, column.align); err != nil {
				return err
			}
		}
		x += column.width
	}
	return nil
}

func drawVATAndTotals(pdf *gopdf.GoPdf, y float64, invoice Invoice) error {
	if err := text(pdf, 42, y, 280, 18, "noto-bold", 11, "Récapitulatif TVA", gopdf.Left); err != nil {
		return err
	}
	y += 22
	if err := text(pdf, 42, y, 75, 14, "noto-bold", 8, "Taux TVA", gopdf.Left); err != nil {
		return err
	}
	if err := text(pdf, 117, y, 95, 14, "noto-bold", 8, "Base HT", gopdf.Right); err != nil {
		return err
	}
	if err := text(pdf, 212, y, 100, 14, "noto-bold", 8, "Montant TVA", gopdf.Right); err != nil {
		return err
	}
	y += 17
	for _, group := range invoice.VAT {
		if err := text(pdf, 42, y, 75, 13, "noto", 8.5, formatVAT(group.Rate), gopdf.Left); err != nil {
			return err
		}
		if err := text(pdf, 117, y, 95, 13, "noto", 8.5, formatMoney(group.TaxableBaseCents), gopdf.Right); err != nil {
			return err
		}
		if err := text(pdf, 212, y, 100, 13, "noto", 8.5, formatMoney(group.VATCents), gopdf.Right); err != nil {
			return err
		}
		y += 18
	}
	const totalX = 355.0
	for _, line := range invoiceTotalLines(invoice) {
		family, size, labelX, labelWidth, valueWidth := "noto", 9.0, totalX, 95.0, 104.0
		if line.boxed {
			y += 2
			if err := pdf.Rectangle(totalX, y-3, totalX+199, y+22, "D", 0, 0); err != nil {
				return err
			}
			family, size, labelX, labelWidth, valueWidth = "noto-bold", 11, totalX+6, 89, 98
		}
		if err := text(pdf, labelX, y, labelWidth, 17, family, size, line.label, gopdf.Left); err != nil {
			return err
		}
		if err := text(pdf, 450, y, valueWidth, 17, family, size, line.value, gopdf.Right); err != nil {
			return err
		}
		if line.boxed {
			y += 30
		} else {
			y += 18
		}
	}
	return nil
}

type invoiceTotalLine struct {
	label string
	value string
	boxed bool
}

func invoiceTotalLines(invoice Invoice) []invoiceTotalLine {
	lines := []invoiceTotalLine{
		{label: "Total HT", value: formatMoney(invoice.TotalHTCents)},
		{label: "Total TVA", value: formatMoney(invoice.TotalVATCents)},
	}
	if showCashRounding(invoice) {
		lines = append(lines, invoiceTotalLine{label: "Arrondi", value: formatCashRounding(invoice.CashRoundingCents)})
	}
	lines = append(lines, invoiceTotalLine{label: "TOTAL TTC", value: formatMoney(invoice.TotalTTCCents), boxed: true})
	if hasAppliedCredit(invoice.CreditAppliedCents) {
		lines = append(lines, invoiceTotalLine{label: "Avoir appliqué", value: "-" + formatMoney(invoice.CreditAppliedCents)})
		lines = append(lines, invoiceTotalLine{label: "NET À PAYER", value: formatMoney(invoice.AmountDueCents), boxed: true})
	}
	return lines
}

func invoiceTotalsBlockHeight(invoice Invoice) float64 {
	height := 44 + float64(len(invoice.VAT))*18
	for _, line := range invoiceTotalLines(invoice) {
		if line.boxed {
			height += 30
		} else {
			height += 18
		}
	}
	return height
}

func hasAppliedCredit(value string) bool {
	cents, ok := new(big.Int).SetString(value, 10)
	return ok && cents.Sign() > 0
}

func showCashRounding(invoice Invoice) bool {
	return invoice.TTCRoundingPolicy == "CASH_0_05" && invoice.CashRoundingCents != "0"
}

func formatCashRounding(value string) string {
	cents, ok := new(big.Int).SetString(value, 10)
	if !ok {
		return "0.00 CHF"
	}
	sign := ""
	if cents.Sign() > 0 {
		sign = "+"
	} else if cents.Sign() < 0 {
		sign = "-"
	}
	cents.Abs(cents)
	major, minor := new(big.Int), new(big.Int)
	major.QuoRem(cents, big.NewInt(100), minor)
	return fmt.Sprintf("%s%s.%02d CHF", sign, major.String(), minor.Int64())
}

func drawFooter(pdf *gopdf.GoPdf, seller SellerSnapshot, page, pages int) error {
	if err := text(pdf, 42, 800, 511, 12, "noto", 7.5, "Merci pour votre confiance.", gopdf.Center); err != nil {
		return err
	}
	identity := strings.Join([]string{seller.LegalName, seller.Address, seller.PostalCode + " " + seller.Locality, seller.Country}, " — ")
	if err := text(pdf, 42, 813, 410, 12, "noto", 7, identity, gopdf.Left); err != nil {
		return err
	}
	return text(pdf, 454, 813, 99, 12, "noto", 7, fmt.Sprintf("Page %d / %d", page, pages), gopdf.Right)
}

func text(pdf *gopdf.GoPdf, x, y, width, height float64, family string, size float64, value string, align int) error {
	if err := setFont(pdf, family, size); err != nil {
		return err
	}
	pdf.SetFillColor(20, 24, 22)
	pdf.SetXY(x, y)
	return pdf.CellWithOption(&gopdf.Rect{W: width, H: height}, value, gopdf.CellOption{Align: align | gopdf.Middle})
}

func wrappedText(pdf *gopdf.GoPdf, x, y, width float64, family string, size float64, value string) (float64, error) {
	if err := setFont(pdf, family, size); err != nil {
		return 0, err
	}
	lines, err := pdf.SplitTextWithWordWrap(value, width)
	if err != nil {
		return 0, err
	}
	if len(lines) == 0 {
		lines = []string{""}
	}
	for index, line := range lines {
		if err = text(pdf, x, y+float64(index)*12, width, 12, family, size, line, gopdf.Left); err != nil {
			return 0, err
		}
	}
	return float64(len(lines)) * 12, nil
}

func setFont(pdf *gopdf.GoPdf, family string, size float64) error {
	if err := pdf.SetFont(family, "", size); err != nil {
		return fmt.Errorf("set PDF font: %w", err)
	}
	return nil
}

func formatQuantity(value string) string {
	if !strings.Contains(value, ".") {
		return value
	}
	return strings.TrimSuffix(strings.TrimRight(value, "0"), ".")
}

func formatMoney(value string) string {
	cents, ok := new(big.Int).SetString(value, 10)
	if !ok {
		return "CHF 0.00"
	}
	negative := cents.Sign() < 0
	cents.Abs(cents)
	major, minor := new(big.Int), new(big.Int)
	major.QuoRem(cents, big.NewInt(100), minor)
	prefix := ""
	if negative {
		prefix = "-"
	}
	return fmt.Sprintf("CHF %s%s.%02d", prefix, major.String(), minor.Int64())
}

func formatVAT(value string) string {
	parts := strings.SplitN(value, ".", 2)
	if len(parts) == 1 {
		return value + ".00 %"
	}
	fraction := parts[1] + "00"
	return parts[0] + "." + fraction[:2] + " %"
}
