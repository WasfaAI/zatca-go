package invoice

const (
	buyerIDSchemeCRN = "CRN"
	buyerIDScheme700 = "700"
	buyerIDLength    = 10
)

func buyerID(p *Party) (string, string) {
	if p.VATNumber != "" || p.CRN == "" {
		return "", ""
	}
	if isUnifiedNumber(p.CRN) {
		return p.CRN, buyerIDScheme700
	}
	return p.CRN, buyerIDSchemeCRN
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
