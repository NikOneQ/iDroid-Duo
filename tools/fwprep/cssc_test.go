// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"testing"
)

// Encodings from the assembler (llvm-mc -mattr=+all); the plain forms run on a processor
// against what CSSC computes: with CSSC_DUMP=FILE this writes them for such a run.
func TestCSSCStub(t *testing.T) {
	for _, c := range []struct {
		name string
		in   uint32
		n    int // instructions; 0: left to ikernel
	}{
		{"ctz x1, x2", 0xDAC01841, 2}, {"ctz w1, w2", 0x5AC01841, 2}, {"cnt x1, x2", 0xDAC01C41, 6},
		{"abs x1, x2", 0xDAC02041, 2}, {"smax x1, x2, x3", 0x9AC36041, 2}, {"umin w1, w2, w3", 0x1AC36C41, 2},
		{"smax x1, x2, #-1", 0x91C3FC41, 3}, {"umin w1, w2, #255", 0x11CFFC41, 3}, {"umax x2, x2, #1", 0x91C40442, 3},
		{"add x0, x1, x2", 0x8B020020, 0},
	} {
		if code, _ := csscStub(c.in); len(code) != c.n {
			t.Errorf("%s: %d instructions, want %d", c.name, len(code), c.n)
		}
	}
	if out := os.Getenv("CSSC_DUMP"); out != "" {
		f, err := os.Create(out)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		dump := func(w uint32) {
			if code, _ := csscStub(w); code != nil {
				fmt.Fprintf(f, "%x", w)
				for _, i := range code {
					fmt.Fprintf(f, " %x", i)
				}
				fmt.Fprintln(f)
			}
		}
		for _, sf := range []uint32{0, 1 << 31} {
			for _, r := range []uint32{2<<5 | 1, 2<<5 | 2} { // another register, the same
				dump(sf | 0x5AC01800 | r)
				dump(sf | 0x5AC02000 | r)
				dump(sf | 0x5AC01C00 | r)
				for op := uint32(0); op < 4; op++ {
					dump(sf | 0x1AC06000 | 3<<16 | op<<10 | r)
					for _, imm := range []uint32{0, 1, 5, 127, 128, 255} {
						dump(sf | 0x11C00000 | op<<18 | imm<<10 | r)
					}
				}
			}
		}
	}
}

func TestFlagsDead(t *testing.T) {
	code := func(w ...uint32) []byte {
		var b []byte
		for _, x := range w {
			b = le.AppendUint32(b, x)
		}
		return b
	}
	const cmp, ret, nop, beq, cset = 0xEB02003F, insnRet, insnNop, 0x54000040, 0x9A9F17E0
	for _, c := range []struct {
		name string
		b    []byte
		want bool
	}{
		{"set again", code(nop, cmp, beq), true}, {"returned", code(nop, ret), true},
		{"read", code(nop, beq, cmp), false}, {"cset", code(cset, ret), false},
		{"cbz to a reader", code(0xB4000060, cmp, ret, beq), false}, // cbz x0, +12
		{"cbz to a return", code(0xB4000060, cmp, beq, ret), true},
		{"tbz to a reader", code(0x36000060, cmp, ret, beq), false},
		{"off the end", code(nop, nop), false},
	} {
		if got := flagsDead(c.b, 0, 0, uint64(len(c.b))); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
