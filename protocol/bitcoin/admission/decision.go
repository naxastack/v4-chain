package admission

import "time"

const SchemaVersion uint32 = 1

type Decision struct {
	Code    Reason
	Missing []Ref
}

func ValidatePolicy(p Policy) Reason {
	if p.MaxAge <= 0 || p.MaxAge > 10*time.Second {
		return InvalidPolicy
	}
	return Ready
}

// CheckLocalBTCAdmission adds bounded owned diagnostics to the pure decision.
func CheckLocalBTCAdmission(s *Snapshot, life Lifecycle, view AcceptedView, needs []Need, now time.Time, p Policy) Decision {
	d := Decision{Code: Check(s, life, view, needs, now, p)}
	if d.Code == DataMissing && s != nil {
		for _, n := range needs {
			if _, ok := s.bindings[n.Ref]; !ok {
				d.Missing = append(d.Missing, n.Ref)
				if len(d.Missing) == 128 {
					break
				}
			}
		}
	}
	return d
}
