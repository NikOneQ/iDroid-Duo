// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// rewriteCmd rewrites the shared cache's code of a prepared root again: for a rewrite added since (each is
// idempotent, unlike the cache's rebases, which are left alone).
func rewriteCmd(args []string) error {
	if len(args) != 1 {
		usage()
	}
	o := HostOptions()
	// The cache's own patches (patchesByCache: the iPhone Duo's are not the iPhone's).
	selectCodePatches(filepath.Join(args[0], cacheDir))
	all, err := filepath.Glob(filepath.Join(args[0], cacheDir, "dyld_shared_cache_arm64e*"))
	if err != nil {
		return err
	}
	for _, p := range all {
		if err := mapFile(p, func(b []byte) error {
			if !strings.HasPrefix(string(b[:7]), "dyld_v1") || filepath.Ext(p) == ".kept" {
				return nil
			}
			maps, err := plainMappings(b)
			if err != nil {
				return err
			}
			for _, m := range maps {
				if m.initp&4 != 0 {
					rewriteCode(b, m, o, nil)
				}
			}
			_, err = applyCodePatches(b)
			return err
		}); err != nil {
			return err
		}
	}
	if err := keepOriginals(filepath.Join(args[0], cacheDir), o); err != nil {
		return err
	}
	made, left, err := stubCache(filepath.Join(args[0], cacheDir))
	fmt.Println("cssc", made, "left", left)
	return err
}
