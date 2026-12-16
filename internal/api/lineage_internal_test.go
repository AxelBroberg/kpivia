// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"testing"

	"github.com/AxelBroberg/kpivia/internal/lineage"
	"github.com/AxelBroberg/kpivia/internal/semantic"
)

func TestBlocksChange(t *testing.T) {
	breaking := []lineage.FieldChange{{Node: "measure:m.x", Kind: lineage.KindMeasure, Name: "x", Change: lineage.ChangeRemoved}}
	certified := &semantic.Model{Certified: true}
	plain := &semantic.Model{}
	for _, c := range []struct {
		name    string
		on      bool
		old     *semantic.Model
		next    *semantic.Model
		changes []lineage.FieldChange
		want    bool
	}{
		{"off by default", false, certified, certified, breaking, false},
		{"certified and breaking", true, certified, certified, breaking, true},
		{"uncertifying in the same save", true, certified, plain, breaking, false},
		{"not certified", true, plain, plain, breaking, false},
		{"nothing breaking", true, certified, certified, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := &Server{deps: Deps{LineageBlockCertified: c.on}}
			if got := s.blocksChange(c.old, c.next, c.changes); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}
