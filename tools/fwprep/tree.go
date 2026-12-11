// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bufio"
	"fmt"
	"os"
)

// treeCmd prints a device tree (an IM4P or its payload) as text, a node a line with its
// properties under it: what another phone's firmware describes, to compare.
func treeCmd(args []string) error {
	if len(args) != 1 {
		usage()
	}
	b, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	if p, err := im4pPayload(b); err == nil {
		b = p
	}
	dt, err := parseDT(b)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	var walk func(n *dtNode, path string)
	walk = func(n *dtNode, path string) {
		name, _ := n.prop("name")
		path += "/" + cstr(name)
		fmt.Fprintln(w, path)
		for _, p := range n.props {
			mark := ""
			if p.placeholder {
				mark = " (placeholder)"
			}
			fmt.Fprintf(w, "    %s%s = %s\n", p.name, mark, show(p.value))
		}
		for _, c := range n.children {
			walk(c, path)
		}
	}
	walk(dt, "")
	return nil
}

// show writes a value as text where it is text, as 32-bit words where it is a few, else in hex.
func show(b []byte) string {
	text := len(b) > 1 && b[len(b)-1] == 0 && b[0] != 0
	for _, c := range b {
		if c != 0 && (c < 32 || c > 126) {
			text = false
		}
	}
	if text {
		return fmt.Sprintf("%q", b[:len(b)-1])
	}
	if len(b)%4 == 0 && len(b) <= 64 {
		words := make([]uint32, len(b)/4)
		for i := range words {
			words[i] = le.Uint32(b[4*i:])
		}
		return fmt.Sprintf("%#x", words)
	}
	if len(b) > 64 {
		return fmt.Sprintf("% x ... (%d bytes)", b[:64], len(b))
	}
	return fmt.Sprintf("% x", b)
}
