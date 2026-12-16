// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package catalog

import (
	"slices"
	"testing"

	"github.com/AxelBroberg/kpivia/internal/datasource"
)

func TestTokens(t *testing.T) {
	for in, want := range map[string][]string{
		"customerEmail_Address2": {"customer", "email", "address", "2"},
		"IPAddress":              {"ip", "address"},
		"first-name":             {"first", "name"},
		"ZIP":                    {"zip"},
		"dob":                    {"dob"},
	} {
		if got := tokens(in); !slices.Equal(got, want) {
			t.Errorf("tokens(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		table, column string
		typ           datasource.Type
		want          SemanticType
		pii           bool
	}{
		{"customers", "email", datasource.TypeString, SemanticEmail, true},
		{"orders", "ContactEmail", datasource.TypeString, SemanticEmail, true},
		{"users", "phone_number", datasource.TypeString, SemanticPhone, true},
		{"employees", "personnummer", datasource.TypeString, SemanticNationalID, true},
		{"customers", "name", datasource.TypeString, SemanticPersonName, true},
		{"products", "name", datasource.TypeString, SemanticNone, false},
		{"customers", "last_name", datasource.TypeString, SemanticPersonName, true},
		{"sessions", "client_ip", datasource.TypeString, SemanticIPAddress, true},
		{"patients", "diagnosis_code", datasource.TypeString, SemanticSensitive, true},
		{"payments", "card_number", datasource.TypeString, SemanticPaymentCard, true},
		{"customers", "date_of_birth", datasource.TypeDate, SemanticBirthDate, true},
		{"customers", "zip", datasource.TypeString, SemanticPostalCode, true},
		{"stores", "latitude", datasource.TypeFloat, SemanticLatitude, false},
		{"orders", "currency", datasource.TypeString, SemanticCurrency, false},
		{"orders", "customer_id", datasource.TypeInteger, SemanticIdentifier, false},
		{"orders", "created_at", datasource.TypeTimestamp, SemanticTime, false},
		{"users", "password_hash", datasource.TypeString, SemanticCredential, true},
		// Words that merely contain a keyword do not match.
		{"orders", "pipeline", datasource.TypeString, SemanticNone, false},
		{"orders", "description", datasource.TypeString, SemanticNone, false},
		{"orders", "shipped", datasource.TypeBoolean, SemanticNone, false},
	} {
		got, pii := Classify(tc.table, tc.column, tc.typ)
		if got != tc.want || pii != tc.pii {
			t.Errorf("%s.%s: %q pii=%v, want %q pii=%v", tc.table, tc.column, got, pii, tc.want, tc.pii)
		}
	}
}
