package invoice

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/WasfaAI/zatca-go/sign"
	"github.com/beevik/etree"
)

const buyerPath = "/Invoice/AccountingCustomerParty/Party"

func testInput(customer *Party) *InvoiceInput {
	issued := time.Date(2030, 1, 5, 10, 30, 0, 0, time.UTC)
	return &InvoiceInput{
		ID:                 "TEST-1",
		UUID:               "11111111-1111-4111-8111-111111111111",
		IssueDate:          issued,
		ActualDeliveryDate: issued.AddDate(0, 0, -10),
		ICV:                1,
		InvoiceTypeCode:    "388",
		PaymentMeansCode:   "10",
		Supplier: SupplierInfo{
			CRN:              "1000000001",
			VATNumber:        "300000000000003",
			RegistrationName: "Test Seller",
			Street:           "Seller Street",
			BuildingNumber:   "1111",
			District:         "Seller District",
			City:             "Seller City",
			PostalCode:       "11111",
		},
		Customer: customer,
		Lines: []InvoiceLine{
			{ID: "1", Name: "خدمة تجريبية", Quantity: 1, UnitCode: "PCE", Price: 100, VATRate: 15},
		},
	}
}

func testBuyer(vat, crn string) *Party {
	return &Party{
		VATNumber:        vat,
		CRN:              crn,
		RegistrationName: "شركة تجريبية",
		Street:           "شارع تجريبي",
		BuildingNumber:   "2222",
		District:         "حي تجريبي",
		City:             "مدينة تجريبية",
		PostalCode:       "22222",
	}
}

func parseInvoice(t *testing.T, raw []byte) *etree.Document {
	t.Helper()
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(raw); err != nil {
		t.Fatalf("invalid xml: %v", err)
	}
	return doc
}

func buildInvoice(t *testing.T, input *InvoiceInput) *etree.Document {
	t.Helper()
	raw, err := BuildInvoiceXML(input)
	if err != nil {
		t.Fatal(err)
	}
	return parseInvoice(t, raw)
}

func textAt(doc *etree.Document, path string) string {
	if el := doc.FindElement(path); el != nil {
		return el.Text()
	}
	return ""
}

func TestBuyerIdentification(t *testing.T) {
	tests := []struct {
		name   string
		vat    string
		crn    string
		scheme string
		id     string
	}{
		{name: "vat number only", vat: "399999999900003"},
		{name: "vat number wins over the commercial registration", vat: "399999999900003", crn: "1010000000"},
		{name: "commercial registration only", crn: "1010000000", scheme: "CRN", id: "1010000000"},
		{name: "unified 700 number", crn: "7000000000", scheme: "700", id: "7000000000"},
		{name: "short number starting with 7 is not a 700 number", crn: "70000", scheme: "CRN", id: "70000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := buildInvoice(t, testInput(testBuyer(tt.vat, tt.crn)))
			if got := textAt(doc, buyerPath+"/PartyTaxScheme/CompanyID"); got != tt.vat {
				t.Fatalf("buyer vat = %q, want %q", got, tt.vat)
			}
			if tt.vat == "" && doc.FindElement(buyerPath+"/PartyTaxScheme") != nil {
				t.Fatal("empty buyer tax scheme written")
			}
			ids := doc.FindElements(buyerPath + "/PartyIdentification/ID")
			if tt.id == "" {
				if len(ids) != 0 {
					t.Fatalf("buyer id written beside the vat number: %q", ids[0].Text())
				}
				return
			}
			if len(ids) != 1 || ids[0].Text() != tt.id || ids[0].SelectAttrValue("schemeID", "") != tt.scheme {
				t.Fatalf("buyer ids = %v, want %s %s", ids, tt.scheme, tt.id)
			}
		})
	}
}

func TestBuyerDetailsAreComplete(t *testing.T) {
	for name, buyer := range map[string]*Party{
		"vat": testBuyer("399999999900003", ""),
		"crn": testBuyer("", "1010000000"),
	} {
		t.Run(name, func(t *testing.T) {
			doc := buildInvoice(t, testInput(buyer))
			for path, want := range map[string]string{
				"/PartyLegalEntity/RegistrationName":        buyer.RegistrationName,
				"/PostalAddress/StreetName":                 buyer.Street,
				"/PostalAddress/BuildingNumber":             buyer.BuildingNumber,
				"/PostalAddress/CitySubdivisionName":        buyer.District,
				"/PostalAddress/CityName":                   buyer.City,
				"/PostalAddress/PostalZone":                 buyer.PostalCode,
				"/PostalAddress/Country/IdentificationCode": "SA",
			} {
				if got := textAt(doc, buyerPath+path); got != want {
					t.Fatalf("%s = %q, want %q", path, got, want)
				}
			}
		})
	}
}

func TestBuyerElementsKeepTheUBLOrder(t *testing.T) {
	doc := buildInvoice(t, testInput(testBuyer("", "1010000000")))
	want := []string{"PartyIdentification", "PostalAddress", "PartyLegalEntity"}
	children := doc.FindElement(buyerPath).ChildElements()
	if len(children) != len(want) {
		t.Fatalf("buyer has %d elements, want %d", len(children), len(want))
	}
	for i, child := range children {
		if child.Tag != want[i] {
			t.Fatalf("element %d = %s, want %s", i, child.Tag, want[i])
		}
	}
}

func TestBuyerWithoutAnyNumberIsNotWritten(t *testing.T) {
	for name, buyer := range map[string]*Party{"no buyer": nil, "no number": testBuyer("", "")} {
		t.Run(name, func(t *testing.T) {
			doc := buildInvoice(t, testInput(buyer))
			if doc.FindElement(buyerPath) != nil {
				t.Fatal("buyer written without a vat number or another id")
			}
		})
	}
}

func TestInvoiceTypeAndSupplyDate(t *testing.T) {
	standard := testInput(testBuyer("", "1010000000"))
	doc := buildInvoice(t, standard)
	if got := doc.FindElement("/Invoice/InvoiceTypeCode").SelectAttrValue("name", ""); got != "0100000" {
		t.Fatalf("standard type = %q", got)
	}
	if got := textAt(doc, "/Invoice/IssueDate"); got != "2030-01-05" {
		t.Fatalf("issue date = %q", got)
	}
	if got := textAt(doc, "/Invoice/Delivery/ActualDeliveryDate"); got != "2029-12-26" {
		t.Fatalf("supply date = %q", got)
	}

	simplified := testInput(nil)
	simplified.IsSimplified = true
	doc = buildInvoice(t, simplified)
	if got := doc.FindElement("/Invoice/InvoiceTypeCode").SelectAttrValue("name", ""); got != "0200000" {
		t.Fatalf("simplified type = %q", got)
	}
	if doc.FindElement("/Invoice/Delivery") != nil {
		t.Fatal("supply date written on a simplified invoice")
	}
}

func TestInvoiceTotals(t *testing.T) {
	doc := buildInvoice(t, testInput(testBuyer("", "1010000000")))
	for path, want := range map[string]string{
		"/Invoice/LegalMonetaryTotal/TaxExclusiveAmount": "100.00",
		"/Invoice/LegalMonetaryTotal/TaxInclusiveAmount": "115.00",
		"/Invoice/LegalMonetaryTotal/PayableAmount":      "115.00",
		"/Invoice/TaxTotal/TaxAmount":                    "15.00",
	} {
		if got := textAt(doc, path); got != want {
			t.Fatalf("%s = %q, want %q", path, got, want)
		}
	}
}

func TestSignedInvoiceCoversTheBuyerID(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1)}
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	input := testInput(testBuyer("", "1010000000"))
	signed, err := PrepareSignedInvoice(input, keyPEM, certDER)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := sign.HashInvoiceXML(signed)
	if err != nil {
		t.Fatal(err)
	}
	if digest != input.InvoiceDigest {
		t.Fatalf("signed xml hash = %s, digest = %s", digest, input.InvoiceDigest)
	}
	if got := textAt(parseInvoice(t, signed), buyerPath+"/PartyIdentification/ID"); got != "1010000000" {
		t.Fatalf("signed buyer id = %q", got)
	}
	changed, err := sign.HashInvoiceXML(bytes.Replace(signed, []byte("1010000000"), []byte("1010000001"), 1))
	if err != nil {
		t.Fatal(err)
	}
	if changed == digest {
		t.Fatal("the buyer id is not covered by the invoice hash")
	}
	if _, err := base64.StdEncoding.DecodeString(input.QRCode); err != nil || input.QRCode == "" {
		t.Fatalf("qr = %q, %v", input.QRCode, err)
	}
}

func testExport(vat string) *InvoiceInput {
	input := testInput(&Party{
		VATNumber:        vat,
		CRN:              "12345-1",
		RegistrationName: "شركة بحرينية تجريبية",
		Street:           "شارع تجريبي",
		City:             "المنامة",
		Country:          "BH",
	})
	input.IsExport = true
	input.Lines[0].VATRate = 0
	return input
}

func TestExportInvoiceBuyer(t *testing.T) {
	for name, vat := range map[string]string{"no vat number": "", "foreign vat number": "200000000000002"} {
		t.Run(name, func(t *testing.T) {
			doc := buildInvoice(t, testExport(vat))
			if got := doc.FindElement("/Invoice/InvoiceTypeCode").SelectAttrValue("name", ""); got != "0100100" {
				t.Fatalf("export type = %q", got)
			}
			for path, want := range map[string]string{
				"/PartyIdentification/ID":                   "12345-1",
				"/PartyLegalEntity/RegistrationName":        "شركة بحرينية تجريبية",
				"/PostalAddress/StreetName":                 "شارع تجريبي",
				"/PostalAddress/CityName":                   "المنامة",
				"/PostalAddress/Country/IdentificationCode": "BH",
			} {
				if got := textAt(doc, buyerPath+path); got != want {
					t.Fatalf("%s = %q, want %q", path, got, want)
				}
			}
			if got := doc.FindElement(buyerPath+"/PartyIdentification/ID").SelectAttrValue("schemeID", ""); got != "OTH" {
				t.Fatalf("buyer id scheme = %q", got)
			}
			for _, path := range []string{
				"/PartyTaxScheme",
				"/PostalAddress/BuildingNumber",
				"/PostalAddress/CitySubdivisionName",
				"/PostalAddress/PostalZone",
			} {
				if doc.FindElement(buyerPath+path) != nil {
					t.Fatalf("%s written on an export invoice", path)
				}
			}
		})
	}
}

func TestZeroTaxCategory(t *testing.T) {
	local := testInput(testBuyer("", "1010000000"))
	local.Lines[0].VATRate = 0
	tests := []struct {
		name    string
		input   *InvoiceInput
		want    zeroTax
		percent string
	}{
		{name: "export", input: testExport(""), want: exportOfServices, percent: "0.00"},
		{name: "local", input: local, want: outOfScope},
	}
	const category = "/Invoice/TaxTotal/TaxSubtotal/TaxCategory"
	const line = "/Invoice/InvoiceLine/Item/ClassifiedTaxCategory"
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := buildInvoice(t, tt.input)
			for path, want := range map[string]string{
				category + "/ID":                            tt.want.Category,
				category + "/Percent":                       "0.00",
				category + "/TaxExemptionReasonCode":        tt.want.ReasonCode,
				category + "/TaxExemptionReason":            tt.want.Reason,
				line + "/ID":                                tt.want.Category,
				line + "/Percent":                           tt.percent,
				"/Invoice/TaxTotal/TaxAmount":               "0.00",
				"/Invoice/LegalMonetaryTotal/PayableAmount": "100.00",
			} {
				if got := textAt(doc, path); got != want {
					t.Fatalf("%s = %q, want %q", path, got, want)
				}
			}
		})
	}
}
