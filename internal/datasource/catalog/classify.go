// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package catalog

import (
	"strings"
	"unicode"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

// SemanticType describes what a column holds, beyond its storage type.
type SemanticType string

// Semantic types inferred by schema sync. Admins may set others.
const (
	SemanticNone        SemanticType = ""
	SemanticIdentifier  SemanticType = "identifier"
	SemanticEmail       SemanticType = "email"
	SemanticPhone       SemanticType = "phone"
	SemanticPersonName  SemanticType = "person_name"
	SemanticAddress     SemanticType = "address"
	SemanticPostalCode  SemanticType = "postal_code"
	SemanticCity        SemanticType = "city"
	SemanticCountry     SemanticType = "country"
	SemanticNationalID  SemanticType = "national_id"
	SemanticPaymentCard SemanticType = "payment_card"
	SemanticBankAccount SemanticType = "bank_account"
	SemanticBirthDate   SemanticType = "birth_date"
	SemanticIPAddress   SemanticType = "ip_address"
	SemanticLatitude    SemanticType = "latitude"
	SemanticLongitude   SemanticType = "longitude"
	SemanticCurrency    SemanticType = "currency"
	SemanticURL         SemanticType = "url"
	SemanticSensitive   SemanticType = "special_category"
	SemanticCredential  SemanticType = "credential"
	SemanticTime        SemanticType = "time"
)

// rule matches column name tokens. A rule matches when the name, split
// into lower-case tokens on case changes and non-alphanumerics, contains
// one of the phrases (a phrase is consecutive tokens).
type rule struct {
	typ     SemanticType
	pii     bool
	phrases []string
}

// rules are checked in order; the first match wins. They only look at
// names, never at data, so classification reads no personal data.
var rules = []rule{
	{SemanticCredential, true, []string{"password", "passwd", "pwd", "secret", "api key", "apikey", "access token", "refresh token", "token", "private key"}},
	{SemanticEmail, true, []string{"email", "e mail", "mail address", "epost"}},
	{SemanticPhone, true, []string{"phone", "telephone", "mobile", "cellphone", "cell phone", "msisdn", "fax", "tel"}},
	{SemanticNationalID, true, []string{"ssn", "social security", "personnummer", "personal number", "personal identity number", "national id", "nin", "tax id", "tin", "passport", "driver license", "drivers license", "driving licence"}},
	{SemanticPaymentCard, true, []string{"card number", "credit card", "cc number", "pan", "cvv", "cvc"}},
	{SemanticBankAccount, true, []string{"iban", "bank account", "account number", "bic", "swift", "clearing number"}},
	{SemanticBirthDate, true, []string{"birth", "birthday", "dob", "birthdate", "date of birth"}},
	{SemanticIPAddress, true, []string{"ip", "ip address", "ipv4", "ipv6", "ipaddress", "client ip", "remote addr"}},
	{SemanticSensitive, true, []string{"gender", "sex", "ethnicity", "race", "religion", "health", "diagnosis", "medical", "disability", "sexual orientation", "political", "trade union", "biometric", "genetic"}},
	{SemanticPersonName, true, []string{"first name", "firstname", "last name", "lastname", "full name", "fullname", "given name", "family name", "surname", "middle name", "maiden name", "contact name", "customer name", "employee name", "person name", "user name", "username"}},
	{SemanticPostalCode, true, []string{"postal code", "postcode", "zip", "zipcode", "zip code", "postnummer"}},
	{SemanticAddress, true, []string{"address", "street", "address line", "adress", "gatuadress"}}, //nolint:misspell // common misspelling and Swedish
	{SemanticLatitude, false, []string{"latitude", "lat"}},
	{SemanticLongitude, false, []string{"longitude", "lng", "lon"}},
	{SemanticCity, false, []string{"city", "town", "municipality", "kommun"}},
	{SemanticCountry, false, []string{"country", "country code"}},
	{SemanticCurrency, false, []string{"currency", "currency code"}},
	{SemanticURL, false, []string{"url", "website", "homepage", "link"}},
}

// personTables are table name tokens whose bare "name" column holds a
// person's name.
var personTables = []string{
	"customer", "customers", "user", "users", "employee", "employees", "person", "people", "persons",
	"contact", "contacts", "member", "members", "patient", "patients", "student", "students",
	"staff", "client", "clients", "account", "accounts", "author", "authors",
}

// Classify infers the semantic type of a column from its table and column
// names and logical type, and whether it likely holds personal data.
func Classify(table, column string, typ datasource.Type) (SemanticType, bool) {
	toks := tokens(column)
	for _, r := range rules {
		for _, p := range r.phrases {
			if hasPhrase(toks, strings.Fields(p)) {
				return r.typ, r.pii
			}
		}
	}
	if len(toks) == 1 && toks[0] == "name" {
		for _, t := range tokens(table) {
			for _, p := range personTables {
				if t == p {
					return SemanticPersonName, true
				}
			}
		}
	}
	if len(toks) > 0 && (toks[len(toks)-1] == "id" || toks[len(toks)-1] == "uuid" || toks[len(toks)-1] == "key") {
		return SemanticIdentifier, false
	}
	switch typ {
	case datasource.TypeDate, datasource.TypeTimestamp:
		return SemanticTime, false
	}
	return SemanticNone, false
}

// tokens splits a name like "customerEmail_Address2" into
// ["customer", "email", "address", "2"].
func tokens(name string) []string {
	var (
		out []string
		cur []rune
	)
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(name)
	for i, r := range rs {
		switch {
		case unicode.IsLetter(r):
			if unicode.IsUpper(r) && len(cur) > 0 {
				prev := rs[i-1]
				nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
					flush()
				}
			} else if len(cur) > 0 && unicode.IsDigit(cur[len(cur)-1]) {
				flush()
			}
			cur = append(cur, r)
		case unicode.IsDigit(r):
			if len(cur) > 0 && !unicode.IsDigit(cur[len(cur)-1]) {
				flush()
			}
			cur = append(cur, r)
		default:
			flush()
		}
	}
	flush()
	return out
}

func hasPhrase(toks, phrase []string) bool {
	if len(phrase) == 0 {
		return false
	}
	for i := 0; i+len(phrase) <= len(toks); i++ {
		match := true
		for j, p := range phrase {
			if toks[i+j] != p {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}
