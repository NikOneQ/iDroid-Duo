// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// The A20's shared cache has some 650,000 CSSC instructions (a minimum, a maximum, a bit
// count in one), which no phone's Arm processor runs and no single plain instruction does.
// ikernel does one in software where it traps (kernel/isa_compat.cpp), a thousand times the
// price. So each in the cache becomes a branch to a few plain instructions and a branch back.
// Those lie in the holes the cache leaves between its subcaches (some 3 MB every 128 MB, so
// that every instruction has one in a branch's reach), in a file of their own beside the
// cache's, made like one so that ikernel maps it with them.

const (
	stubsFile   = "dyld_shared_cache_arm64e_x1.stubs"
	keptFile    = "dyld_shared_cache_arm64e_x1.kept" // keepOriginals
	guestPage   = 0x4000
	branchReach = 127 << 20
)

// csscStub is the plain form of a CSSC instruction, without the branch back: nil where w is
// none, or one that is left to ikernel. flags says it changes the condition flags.
func csscStub(w uint32) (code []uint32, flags bool) {
	sf := w & (1 << 31)
	rd, rn, rm := w&0x1F, w>>5&0x1F, w>>16&0x1F
	const gt, hi, lt, lo, ge = 12, 8, 11, 3, 10
	conds := [4]uint32{gt, hi, lt, lo} // SMAX, UMAX, SMIN, UMIN: Xn is the answer where Xn ? Xm
	switch {
	case w&0x7FFFFC00 == 0x5AC01800: // CTZ
		return []uint32{sf | 0x5AC00000 | rn<<5 | rd, sf | 0x5AC01000 | rd<<5 | rd}, false // RBIT, CLZ
	case w&0x7FFFFC00 == 0x5AC01C00: // CNT, in a vector register kept below the red zone
		fmov := uint32(0x1E270000) // FMOV S31, Wn
		if sf != 0 {
			fmov = 0x9E670000 // FMOV D31, Xn
		}
		const below = (-160 & 0x1FF) << 12
		return []uint32{0x3C800000 | below | 31<<5 | 31, fmov | rn<<5 | 31, // STUR Q31, [SP, #-160]
			0x0E205800 | 31<<5 | 31, 0x0E31B800 | 31<<5 | 31, // CNT V31.8B; ADDV B31
			0x1E260000 | 31<<5 | rd, 0x3CC00000 | below | 31<<5 | 31}, false // FMOV Wd, S31; LDUR
	case w&0x7FFFFC00 == 0x5AC02000: // ABS
		if rn == 31 {
			return nil, false
		}
		return []uint32{sf | 0x7100001F | rn<<5, // CMP Xn, #0; CNEG
			sf | 0x5A800400 | rn<<16 | ge<<12 | rn<<5 | rd}, true
	case w&0x7FE0F000 == 0x1AC06000: // two registers
		c := conds[w>>10&3]
		return []uint32{sf | 0x6B00001F | rm<<16 | rn<<5, // CMP Xn, Xm; CSEL
			sf | 0x1A800000 | rm<<16 | c<<12 | rn<<5 | rd}, true
	case w&0x7FF00000 == 0x11C00000: // a register and an immediate
		if rn == 31 {
			return nil, false
		}
		op := w >> 18 & 3
		c, imm := conds[op], int32(w>>10&0xFF)
		if op&1 == 0 {
			imm = int32(int8(imm))
		}
		mov := sf | 0x52800000 | uint32(imm)<<5 | rd // MOVZ
		cmp := sf | 0x7100001F | uint32(imm)<<10 | rn<<5
		if imm < 0 {
			mov = sf | 0x12800000 | uint32(^imm)<<5 | rd // MOVN
			cmp = sf | 0x3100001F | uint32(-imm)<<10 | rn<<5
		}
		if rd != rn {
			return []uint32{mov, sf | 0x6B00001F | rd<<16 | rn<<5, sf | 0x1A800000 | rd<<16 | c<<12 | rn<<5 | rd}, true
		}
		out := []uint32{cmp, 0x54000000 | 2<<5 | c, mov} // B.cond over the MOV
		if sf == 0 {
			out = append(out, 0x2A0003E0|rd<<16|rd) // MOV Wd, Wd: the upper half is zero either way
		}
		return out, true
	}
	return nil, false
}

func isCSSC(w uint32) bool {
	return w&0x7FFFFC00 == 0x5AC01800 || w&0x7FFFFC00 == 0x5AC01C00 || w&0x7FFFFC00 == 0x5AC02000 ||
		w&0x7FE0F000 == 0x1AC06000 || w&0x7FF00000 == 0x11C00000
}

// flagsDead reports whether nothing reads the condition flags an instruction at b[at:] finds,
// before they are set again: in a compiler's code, where a call and a return end their life.
func flagsDead(b []byte, at, from, to uint64) bool {
	work, seen := []uint64{at}, map[uint64]bool{}
	for budget := 96; len(work) > 0; {
		p := work[len(work)-1]
		work = work[:len(work)-1]
		for {
			if budget--; budget < 0 || p < from || p+4 > to {
				return false
			}
			if seen[p] {
				break
			}
			seen[p] = true
			w := le.Uint32(b[p:])
			switch {
			case w&0xFF000000 == 0x54000000, // B.cond, BC.cond
				w&0x1FE00000 == 0x1A800000, w&0x1FE00000 == 0x1A400000, w&0x1FE00000 == 0x1A000000, // CSEL, CCMP, ADC
				w&0xFF200C00 == 0x1E200C00, w&0xFF200C00 == 0x1E200400, // FCSEL, FCCMP
				w&0xFFFFFFE0 == 0xD53B4200, w&0xFFF8F01F == 0xD500401F: // MRS NZCV, CFINV and others
				return false
			case w&0x3F000000 == 0x31000000, w&0x3F000000 == 0x2B000000, // ADDS, SUBS
				w&0x7F800000 == 0x72000000, w&0x7F000000 == 0x6A000000, // ANDS, BICS
				w&0xFF20FC07 == 0x1E202000,                             // FCMP
				w&0xFE000000 == 0xD6000000, w&0xFC000000 == 0x94000000, // BR, BLR, RET; BL
				w&0xFFE0001F == 0xD4200000, w == 0: // BRK, UDF
				goto next
			case w&0xFC000000 == 0x14000000: // B
				p = uint64(int64(p) + int64(int32(w<<6))>>4)
				continue
			case w&0x7E000000 == 0x34000000: // CBZ, CBNZ
				work = append(work, uint64(int64(p)+int64(int32(w<<8)>>11&^3)))
			case w&0x7E000000 == 0x36000000: // TBZ, TBNZ
				work = append(work, uint64(int64(p)+int64(int32(w<<13)>>16&^3)))
			}
			p += 4
		}
	next:
	}
	return true
}

type csscSite struct {
	addr, off uint64 // in the cache; in its file
	code      []uint32
}

type gap struct{ at, end uint64 }

// stubCache makes the cache's CSSC instructions branches to their plain forms. How many became
// branches, and how many are left to ikernel.
func stubCache(dir string) (made, left int, err error) {
	// A cache that has stubs gets a further file where this build makes more of them.
	out := stubsFile
	for i := 1; ; i++ {
		if _, err := os.Stat(filepath.Join(dir, out)); err != nil {
			break
		}
		out = fmt.Sprintf("%s%d", stubsFile, i)
	}
	all, err := filepath.Glob(filepath.Join(dir, "dyld_shared_cache_arm64e_x1*"))
	if err != nil || len(all) == 0 {
		return 0, 0, err
	}
	type found struct {
		path  string
		sites []csscSite
		left  int
	}
	var mu sync.Mutex
	var files []found
	var used []mapping
	var failure error
	var wg sync.WaitGroup
	limit := make(chan struct{}, workers)
	for _, p := range all {
		if filepath.Ext(p) == ".kept" {
			continue
		}
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			limit <- struct{}{}
			defer func() { <-limit }()
			f := found{path: p}
			var maps []mapping
			err := mapFile(p, func(b []byte) error {
				if !strings.HasPrefix(string(b[:7]), "dyld_v1") {
					return nil
				}
				var err error
				if maps, err = plainMappings(b); err != nil { // (the kept file's lie over the cache's own)
					return err
				}
				for _, m := range maps {
					if m.initp&4 != 0 {
						s, l := findCSSC(b, m)
						f.sites, f.left = append(f.sites, s...), f.left+l
					}
				}
				return nil
			})
			mu.Lock()
			defer mu.Unlock()
			if err != nil && failure == nil {
				failure = err
			}
			files, used = append(files, f), append(used, maps...)
		}(p)
	}
	wg.Wait()
	if failure != nil {
		return 0, 0, failure
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	gaps := cacheGaps(used)
	if len(gaps) == 0 {
		return 0, 0, fmt.Errorf("no room for stubs between the subcaches")
	}

	// Each site's stub, in the nearest hole that has room for it.
	type blob struct {
		at    uint64
		words []uint32
	}
	blobs := make([]blob, len(gaps))
	for i := range gaps {
		blobs[i].at = gaps[i].at
	}
	patches := make([]map[uint64]uint32, len(files))
	for fi := range files {
		patches[fi] = map[uint64]uint32{}
		left += files[fi].left
		for _, s := range files[fi].sites {
			need := uint64(len(s.code)+1) * 4
			best, dist := -1, uint64(branchReach)
			for i := range gaps {
				at := blobs[i].at + uint64(len(blobs[i].words))*4
				d := at - s.addr
				if at < s.addr {
					d = s.addr - at
				}
				if at+need <= gaps[i].end && d < dist {
					best, dist = i, d
				}
			}
			if best < 0 {
				left++
				continue
			}
			bl := &blobs[best]
			at := bl.at + uint64(len(bl.words))*4
			bl.words = append(append(bl.words, s.code...), branch(at+need-4, s.addr+4))
			patches[fi][s.off] = branch(s.addr, at)
			made++
		}
	}

	if made == 0 {
		return 0, left, nil
	}

	// The stubs first, then the branches to them; the file takes its name last of all.
	const headerSize = guestPage
	head := make([]byte, headerSize)
	copy(head, "dyld_v1arm64ex1")
	le.PutUint32(head[0x10:], 0x200)
	var body []byte
	n := uint32(0)
	for _, bl := range blobs {
		if len(bl.words) == 0 {
			continue
		}
		size := (uint64(len(bl.words))*4 + guestPage - 1) &^ (guestPage - 1)
		rec := head[0x200+n*32:]
		le.PutUint64(rec, bl.at)
		le.PutUint64(rec[8:], size)
		le.PutUint64(rec[16:], uint64(headerSize+len(body)))
		le.PutUint32(rec[24:], 5)
		le.PutUint32(rec[28:], 5)
		n++
		page := make([]byte, size)
		for i, w := range bl.words {
			le.PutUint32(page[i*4:], w)
		}
		body = append(body, page...)
	}
	le.PutUint32(head[0x14:], n)
	tmp := filepath.Join(dir, "stubs.tmp")
	if err := os.WriteFile(tmp, append(head, body...), 0o644); err != nil {
		return 0, 0, err
	}
	for fi, f := range files {
		if len(patches[fi]) == 0 {
			continue
		}
		if err := mapFile(f.path, func(b []byte) error {
			for off, w := range patches[fi] {
				le.PutUint32(b[off:], w)
			}
			return nil
		}); err != nil {
			return 0, 0, err
		}
	}
	return made, left, os.Rename(tmp, filepath.Join(dir, out))
}

// cacheGaps is the holes between the cache's mappings, whole guest pages of them, each at
// least 64 KiB, and only those an executable mapping is beside (the data's neighbours slide).
func cacheGaps(used []mapping) []gap {
	sort.Slice(used, func(i, j int) bool { return used[i].addr < used[j].addr })
	var out []gap
	for i := 1; i < len(used); i++ {
		a, b := used[i-1], used[i]
		at, end := (a.addr+a.size+guestPage-1)&^(guestPage-1), b.addr&^(guestPage-1)
		if a.initp&4 == 0 && b.initp&4 == 0 || end < at+0x10000 || end-at > 8<<20 {
			continue
		}
		out = append(out, gap{at, end})
	}
	return out
}

// findCSSC is the CSSC instructions of the images in the executable mapping m that get stubs,
// and how many do not (the flags they would change are read, or the kind has no stub).
func findCSSC(b []byte, m mapping) (sites []csscSite, left int) {
	end := m.foff + m.size
	for h := m.foff; h+32 <= end; h += 0x1000 {
		if le.Uint32(b[h:]) != machMagic64 || le.Uint32(b[h+4:]) != cpuTypeArm64 {
			continue
		}
		for _, r := range instrSections(b, loadCommands(b, h, end), m) {
			for off := r[0]; off+4 <= r[1]; off += 4 {
				w := le.Uint32(b[off:])
				if !isCSSC(w) {
					continue
				}
				code, changes := csscStub(w)
				if code == nil || changes && !flagsDead(b, off+4, r[0], r[1]) {
					left++
					continue
				}
				sites = append(sites, csscSite{addr: m.addr + off - m.foff, off: off, code: code})
			}
		}
	}
	return sites, left
}

// instrSections is where an image's instruction sections that the mapping m holds lie in its file.
func instrSections(b []byte, cmds [][3]uint64, m mapping) (out [][2]uint64) {
	for _, c := range cmds {
		lc, size := c[0], c[2]
		if c[1] != lcSegment64 || size < 72 {
			continue
		}
		nsects := uint64(le.Uint32(b[lc+64:]))
		for s := lc + 72; s+80 <= lc+size && nsects > 0; s, nsects = s+80, nsects-1 {
			addr, ssize, flags := le.Uint64(b[s+32:]), le.Uint64(b[s+40:]), le.Uint32(b[s+64:])
			if flags&(sectInstrPure|sectInstrSome) == 0 || addr < m.addr || addr+ssize > m.addr+m.size {
				continue
			}
			from := m.foff + addr - m.addr
			out = append(out, [2]uint64{from, from + ssize})
		}
	}
	return out
}

// keepOriginals makes the code of the images that check themselves (codeKeep) plain as every
// other's, and puts their own aside, in a file made like the cache's: corecrypto's self-test
// hashes its code and fails on any change, and one program alone runs that test
// (cc_fips_test), to which ikernel gives the original (kernel/loader.cpp). Every process used
// to trap in each of the library's functions, 25 million times in a boot.
func keepOriginals(dir string, o Options) error {
	if _, err := os.Stat(filepath.Join(dir, keptFile)); err == nil {
		return nil
	}
	all, err := filepath.Glob(filepath.Join(dir, "dyld_shared_cache_arm64e_x1*"))
	if err != nil || len(all) == 0 { // (a watch's cache is not of arm64e.x1)
		return err
	}
	head := make([]byte, guestPage)
	copy(head, "dyld_v1arm64ex1")
	le.PutUint32(head[0x10:], 0x200)
	var body []byte
	n := uint32(0)
	type change struct {
		path   string
		ranges [][2]uint64
	}
	var changes []change
	for _, p := range all {
		var ranges [][2]uint64
		if err := mapFile(p, func(b []byte) error {
			if !strings.HasPrefix(string(b[:7]), "dyld_v1") {
				return nil
			}
			maps, err := plainMappings(b)
			if err != nil {
				return err
			}
			for _, m := range maps {
				if m.initp&4 == 0 {
					continue
				}
				for h := m.foff; h+32 <= m.foff+m.size; h += 0x1000 {
					if le.Uint32(b[h:]) != machMagic64 || le.Uint32(b[h+4:]) != cpuTypeArm64 {
						continue
					}
					cmds := loadCommands(b, h, m.foff+m.size)
					if !codeKeep[installName(b, cmds)] {
						continue
					}
					own := instrSections(b, cmds, m)
					if len(own) == 0 {
						continue
					}
					lo, hi := own[0][0], own[0][1]
					for _, r := range own {
						lo, hi = min(lo, r[0]), max(hi, r[1])
					}
					// Whole guest pages, of the addresses: the file's offsets go with them.
					loAddr := (m.addr + lo - m.foff) &^ (guestPage - 1)
					hiAddr := min((m.addr+hi-m.foff+guestPage-1)&^(guestPage-1), m.addr+m.size)
					rec := head[0x200+n*32:]
					le.PutUint64(rec, loAddr)
					le.PutUint64(rec[8:], hiAddr-loAddr)
					le.PutUint64(rec[16:], uint64(guestPage+len(body)))
					le.PutUint32(rec[24:], 5)
					le.PutUint32(rec[28:], 5)
					n++
					body = append(body, b[m.foff+loAddr-m.addr:m.foff+hiAddr-m.addr]...)
					ranges = append(ranges, own...)
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if len(ranges) > 0 {
			changes = append(changes, change{p, ranges})
		}
	}
	le.PutUint32(head[0x14:], n)
	tmp := filepath.Join(dir, "kept.tmp")
	if err := os.WriteFile(tmp, append(head, body...), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, keptFile)); err != nil {
		return err
	}
	for _, c := range changes {
		if err := mapFile(c.path, func(b []byte) error {
			for _, r := range c.ranges {
				rewriteRange(b, r[0], r[1]-r[0], o)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
