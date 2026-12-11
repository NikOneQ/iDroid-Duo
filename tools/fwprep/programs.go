// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// rewritePrograms rewrites the instructions of every Mach-O of the root outside the shared
// cache (the programs, dyld, the bundles) as rewriteCode does the cache's images: an
// arm64e.x1 program has PAC-LR in every function, and each would be a trap. Their signatures
// no longer match their pages, which nothing here checks (ikernel reads the entitlements).
func rewritePrograms(root string, o Options) error {
	paths := make(chan string, 1024)
	var wg sync.WaitGroup
	var once sync.Once
	var failure error
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range paths {
				if err := rewriteProgram(p, o); err != nil {
					once.Do(func() { failure = err })
				}
			}
		}()
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "com.apple.dyld" {
			return filepath.SkipDir // the cache: prepareCache's
		}
		if d.Type().IsRegular() {
			paths <- path
		}
		return nil
	})
	close(paths)
	wg.Wait()
	if err != nil {
		return err
	}
	return failure
}

func rewriteProgram(path string, o Options) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	head := make([]byte, 16)
	n, _ := f.Read(head)
	f.Close()
	// Thin images alone: the firmware has no others.
	if n < 16 || le.Uint32(head) != machMagic64 || le.Uint32(head[4:]) != cpuTypeArm64 {
		return nil
	}
	return mapFile(path, func(b []byte) error {
		cmds := loadCommands(b, 0, uint64(len(b)))
		for _, c := range cmds {
			lc, size := c[0], c[2]
			if c[1] != lcSegment64 || size < 72 {
				continue
			}
			nsects := uint64(le.Uint32(b[lc+64:]))
			for s := lc + 72; s+80 <= lc+size && nsects > 0; s, nsects = s+80, nsects-1 {
				ssize, off, flags := le.Uint64(b[s+40:]), uint64(le.Uint32(b[s+48:])), le.Uint32(b[s+64:])
				if flags&(sectInstrPure|sectInstrSome) == 0 || off == 0 || off+ssize > uint64(len(b)) {
					continue
				}
				rewriteRange(b, off, ssize, o)
			}
		}
		return nil
	})
}
