// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"path/filepath"
	"strings"
)

// rewriteCmd rewrites the code of a prepared root again: for a rewrite added since (each is
// idempotent, unlike the cache's rebases, which are left alone).
func rewriteCmd(args []string) error {
	if len(args) != 1 {
		usage()
	}
	o := HostOptions()
	all, err := filepath.Glob(filepath.Join(args[0], cacheDir, "dyld_shared_cache_arm64e*"))
	if err != nil {
		return err
	}
	for _, p := range all {
		if err := mapFile(p, func(b []byte) error {
			if !strings.HasPrefix(string(b[:7]), "dyld_v1") {
				return nil
			}
			for _, m := range plainMappings(b) {
				if m.initp&4 != 0 {
					rewriteCode(b, m, o)
				}
			}
			_, err := applyCodePatches(b)
			return err
		}); err != nil {
			return err
		}
	}
	return rewritePrograms(args[0], o)
}
