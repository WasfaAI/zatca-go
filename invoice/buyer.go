package invoice

const (
	buyerIDSchemeCRN = "CRN"
	buyerIDScheme700 = "700"
	buyerIDSchemeOTH = "OTH"
	buyerIDLength    = 10

	countrySaudi = "SA"
)

func (p *Party) countryCode() string {
	if p.Country == "" {
		return countrySaudi
	}
	return p.Country
}

func buyerID(p *Party, vatNumber string) (string, string) {
	if vatNumber != "" || p.CRN == "" {
		return "", ""
	}
	if p.countryCode() != countrySaudi {
		return p.CRN, buyerIDSchemeOTH
	}
	if isUnifiedNumber(p.CRN) {
		return p.CRN, buyerIDScheme700
	}
	return p.CRN, buyerIDSchemeCRN
}

func buyerVATNumber(input *InvoiceInput) string {
	if input.Customer == nil || input.IsExport {
		return ""
	}
	return input.Customer.VATNumber
}

func isUnifiedNumber(value string) bool {
	if len(value) != buyerIDLength || value[0] != '7' {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
