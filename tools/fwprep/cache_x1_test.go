// SPDX-License-Identifier: GPL-3.0-or-later

package main

import "testing"

// Encodings from the assembler (llvm-mc -mattr=+all).
func TestPlainX1(t *testing.T) {
	for _, c := range []struct {
		name     string
		in, want uint32
	}{
		{"pacibsppc", 0xDAC1A7FE, insnNop},
		{"paciasppc", 0xDAC1A3FE, insnNop},
		{"pacnbibsppc", 0xDAC187FE, insnNop},
		{"pacib171615", 0xDAC18FFE, insnNop},
		{"autia171615", 0xDAC1BBFE, insnNop},
		{"autibsppcr x3", 0xDAC1947E, insnNop},
		{"autibsppc #-64", 0xF3A0021F, insnNop},
		{"retabsppc #-64", 0x5520021F, insnRet},
		{"retaasppcr x3", 0xD65F0BE3, insnRet},
		{"addpt sp, x1, x2, lsl #3", 0x9A022C3F, 0x8B226C3F},
		{"addpt x25, x24, x9, lsl #5", 0x9A093719, 0x8B091719},
		{"addpt sp, x1, x2, lsl #5", 0x9A02343F, 0},
		{"subpt x0, x1, x2, lsl #4", 0xDA023020, 0xCB227020},
		{"maddpt x0, x1, x2, x3", 0x9B620C20, 0x9B020C20},
		{"msubpt x0, x1, x2, x3", 0x9B628C20, 0x9B028C20},
		{"umin w1, w2, w3", 0x1AC36C41, 0},
		{"add x0, x1, x2", 0x8B020020, 0},
	} {
		if got := plainX1(c.in); got != c.want {
			t.Errorf("%s: %#x, want %#x", c.name, got, c.want)
		}
	}
}
