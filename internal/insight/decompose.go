// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package insight

import (
	"math/big"
	"sort"
)

// segment is one dimension value with its numbers in both periods. For an
// additive measure only num is used. For a ratio, num and den are the
// numerator and denominator measures.
type segment struct {
	key              string
	prevNum, currNum *big.Rat
	prevDen, currDen *big.Rat
}

// effect is the exact contribution of one segment to the change of the
// metric: delta = rate + mix for ratios, and delta alone for additive
// measures.
type effect struct {
	key        string
	delta      *big.Rat
	rate, mix  *big.Rat
	prev, curr *big.Rat // the segment's own value (for ratios its rate), nil when undefined
}

func newSeg(key string) *segment {
	return &segment{key: key, prevNum: new(big.Rat), currNum: new(big.Rat), prevDen: new(big.Rat), currDen: new(big.Rat)}
}

// decomposeAdditive splits the change of a sum-like measure into per-value
// changes. The deltas add up to the total change exactly.
func decomposeAdditive(segs []*segment) (effects []effect, total *big.Rat) {
	total = new(big.Rat)
	for _, s := range segs {
		d := new(big.Rat).Sub(s.currNum, s.prevNum)
		total.Add(total, d)
		effects = append(effects, effect{key: s.key, delta: d, prev: s.prevNum, curr: s.currNum})
	}
	return effects, total
}

// decomposeRatio splits the change of a ratio num/den into per-value rate and
// mix effects. With the weight w = den(value)/den(total) and the value's own
// rate r = num/den, the change of the overall ratio R is
//
//	ΔR = Σ w1·(r1−r0)  +  Σ (w1−w0)·(r0−R0)
//	     rate effect       mix effect
//
// (the second sum equals Σ(w1−w0)·r0 because the weights sum to one in both
// periods). A value without data in a period has weight zero there; its
// missing rate is taken as the other period's rate, so it contributes mix
// only. Everything is exact, so the effects sum to R1−R0 with no residue.
// ok is false when the ratio is undefined in a period (total denominator 0).
func decomposeRatio(segs []*segment) (effects []effect, totalPrev, totalCurr *big.Rat, ok bool) {
	n0, d0, n1, d1 := new(big.Rat), new(big.Rat), new(big.Rat), new(big.Rat)
	for _, s := range segs {
		n0.Add(n0, s.prevNum)
		d0.Add(d0, s.prevDen)
		n1.Add(n1, s.currNum)
		d1.Add(d1, s.currDen)
	}
	if d0.Sign() == 0 || d1.Sign() == 0 {
		return nil, nil, nil, false
	}
	r0 := new(big.Rat).Quo(n0, d0)
	r1 := new(big.Rat).Quo(n1, d1)
	for _, s := range segs {
		w0 := new(big.Rat).Quo(s.prevDen, d0)
		w1 := new(big.Rat).Quo(s.currDen, d1)
		var sr0, sr1 *big.Rat
		if s.prevDen.Sign() != 0 {
			sr0 = new(big.Rat).Quo(s.prevNum, s.prevDen)
		}
		if s.currDen.Sign() != 0 {
			sr1 = new(big.Rat).Quo(s.currNum, s.currDen)
		}
		eff0, eff1 := sr0, sr1
		if eff0 == nil {
			eff0 = r0 // w0 is zero, so the choice does not change the sum
		}
		if eff1 == nil {
			eff1 = eff0
		}
		rate := new(big.Rat).Mul(w1, new(big.Rat).Sub(eff1, eff0))
		mix := new(big.Rat).Mul(new(big.Rat).Sub(w1, w0), new(big.Rat).Sub(eff0, r0))
		effects = append(effects, effect{
			key: s.key, rate: rate, mix: mix, delta: new(big.Rat).Add(rate, mix), prev: sr0, curr: sr1,
		})
	}
	return effects, r0, r1, true
}

// rank orders effects by absolute contribution, largest first, then by key
// so results are deterministic.
func rank(effects []effect) {
	sort.SliceStable(effects, func(i, j int) bool {
		a := new(big.Rat).Abs(effects[i].delta)
		b := new(big.Rat).Abs(effects[j].delta)
		if c := a.Cmp(b); c != 0 {
			return c > 0
		}
		return effects[i].key < effects[j].key
	})
}
