package admission

import (
	"testing"
	"time"
)

func TestAdmissionPolicyViewDomainAndBudget(t *testing.T) {
	now := time.Now()
	v := AcceptedView{ChainID: "test"}
	n := Need{Size: 10}
	s, e := NewSnapshot(1, 1, v, now, []Binding{{Need: n, TxCount: 1}})
	if e != nil {
		t.Fatal(e)
	}
	life := Lifecycle{Enabled: true, Running: true, Generation: 1}
	if Check(s, life, v, []Need{n}, now, Policy{}) != InvalidPolicy {
		t.Fatal("empty policy")
	}
	wrong := v
	wrong.Rule = 2
	if Check(s, life, wrong, []Need{n}, now, DefaultPolicy()) != ViewMismatch {
		t.Fatal("view mismatch")
	}
	bad := n
	bad.Digest[0] = 1
	if Check(s, life, v, []Need{bad}, now, DefaultPolicy()) != ContentMismatch {
		t.Fatal("content mismatch")
	}
	life.Enabled = false
	if Check(s, life, v, []Need{n}, now, DefaultPolicy()) != Disabled {
		t.Fatal("disabled")
	}
	life.Enabled = true
	if Check(s, life, v, make([]Need, 129), now, DefaultPolicy()) != BudgetExceeded {
		t.Fatal("need limit")
	}
	var bindings []Binding
	var needs []Need
	for i := 0; i < 9; i++ {
		item := Need{Ref: Ref{Block: Hash{byte(i)}}, Size: 10}
		bindings = append(bindings, Binding{Need: item, TxCount: 1})
		needs = append(needs, item)
	}
	s, e = NewSnapshot(2, 1, v, now, bindings)
	if e != nil {
		t.Fatal(e)
	}
	if Check(s, life, v, needs[:8], now, DefaultPolicy()) != Ready || Check(s, life, v, needs, now, DefaultPolicy()) != BudgetExceeded {
		t.Fatal("block budget")
	}
	needs[0].Ref.Index = 9
	d := CheckLocalBTCAdmission(s, life, v, needs[:1], now, DefaultPolicy())
	if d.Code != DataMissing || len(d.Missing) != 1 {
		t.Fatal(d)
	}
}
