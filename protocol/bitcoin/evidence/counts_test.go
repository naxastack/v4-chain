package evidence

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/btcsuite/btcd/wire"
)

func TestRejectImpossibleVectorCountsBeforeDecoderAllocation(t *testing.T) {
	for _, witness := range []bool{false, true} {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.LittleEndian, int32(2))
		if witness {
			b.Write([]byte{0, 1})
		}
		_ = wire.WriteVarInt(&b, 0, 100000)
		if e := checkCounts(b.Bytes()); e == nil {
			t.Fatal("oversized advertised input count admitted")
		}
	}
	raw := rawTx(t, 1000)
	if e := checkCounts(raw); e != nil {
		t.Fatal("normal transaction rejected", e)
	}
	tx := new(wire.MsgTx)
	_ = tx.Deserialize(bytes.NewReader(raw))
	tx.TxIn[0].Witness = wire.TxWitness{[]byte{1}}
	var b bytes.Buffer
	_ = tx.Serialize(&b)
	if e := checkCounts(b.Bytes()); e != nil {
		t.Fatal("witness transaction rejected", e)
	}
	var malicious bytes.Buffer
	malicious.Write(raw[:4])
	malicious.Write([]byte{0, 1})
	malicious.Write(raw[4 : len(raw)-4])
	_ = wire.WriteVarInt(&malicious, 0, 1000000)
	malicious.Write(raw[len(raw)-4:])
	if e := checkCounts(malicious.Bytes()); e == nil {
		t.Fatal("impossible witness vector count admitted")
	}
	// One minimum input followed by an output count impossible for remaining bytes.
	b.Reset()
	_ = binary.Write(&b, binary.LittleEndian, int32(2))
	b.WriteByte(1)
	b.Write(make([]byte, 41))
	_ = wire.WriteVarInt(&b, 0, 100000)
	if e := checkCounts(b.Bytes()); e == nil {
		t.Fatal("oversized advertised output count admitted")
	}
}
