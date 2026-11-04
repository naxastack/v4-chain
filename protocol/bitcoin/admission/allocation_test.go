package admission

import (
	"bytes"
	"encoding/binary"
	"runtime"
	"testing"

	"github.com/btcsuite/btcd/wire"
)

// The raw count is bounded by wire bytes before any count-sized allocation.
func TestTruncatedBlockCountsRejectBeforeAllocation(t *testing.T) {
	for _, kind := range []string{"transactions", "inputs", "outputs", "witness"} {
		t.Run(kind, func(t *testing.T) {
			var b bytes.Buffer
			var header wire.BlockHeader
			_ = header.Serialize(&b)
			if kind == "transactions" {
				_ = wire.WriteVarInt(&b, 0, 400000)
			} else {
				b.WriteByte(1)
				_ = binary.Write(&b, binary.LittleEndian, uint32(2))
				b.Write([]byte{0, 1})
				if kind == "inputs" {
					_ = wire.WriteVarInt(&b, 0, 90000)
				} else {
					b.WriteByte(1)
					b.Write(make([]byte, 36))
					b.WriteByte(0)
					b.Write(make([]byte, 4))
					if kind == "outputs" {
						_ = wire.WriteVarInt(&b, 0, 400000)
					} else {
						b.WriteByte(1)
						b.Write(make([]byte, 8))
						b.WriteByte(0)
						_ = wire.WriteVarInt(&b, 0, 4000000)
					}
				}
			}
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			got, e := BindCompleteBlock(b.Bytes(), Hash(header.BlockHash()), nil)
			runtime.ReadMemStats(&after)
			allocated := after.TotalAlloc - before.TotalAlloc
			t.Logf("wire=%d allocated=%d error=%v", b.Len(), allocated, e)
			if e == nil || len(got) != 0 {
				t.Fatal("malformed count granted binding")
			}
			if allocated > 1<<20 {
				t.Fatalf("rejected count allocated %d bytes; limit 1 MiB", allocated)
			}
		})
	}
}
