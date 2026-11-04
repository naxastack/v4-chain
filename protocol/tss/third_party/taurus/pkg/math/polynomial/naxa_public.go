package polynomial

import (
	"errors"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
)

// PublicCoefficient exposes a fresh public point for validation, not a secret
// scalar. It changes no polynomial arithmetic or serialization convention.
func (p *Exponent) PublicCoefficient(index int) (curve.Point, error) {
	if p == nil || index < 0 || index > p.Degree() {
		return nil, errors.New("coefficient outside public polynomial")
	}
	if p.IsConstant {
		if index == 0 {
			return p.group.NewPoint(), nil
		}
		index--
	}
	return p.group.NewPoint().Add(p.coefficients[index]), nil
}
