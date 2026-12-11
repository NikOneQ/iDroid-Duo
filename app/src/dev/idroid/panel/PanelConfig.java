// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

import android.content.Context;
import android.util.DisplayMetrics;

/**
 * The panel iOS boots with: one of the iPhone Duo's two, the one of the shape of the screen the
 * app is on. The outer is 1398 x 2034 at 460 ppi, the inner 2670 x 1878 at 430 ppi.
 */
final class PanelConfig {
    static final PanelConfig OUTER = new PanelConfig(1398, 2034, 460), INNER = new PanelConfig(2670, 1878, 430);

    final int width, height, ppi;

    private PanelConfig(int width, int height, int ppi) {
        this.width = width;
        this.height = height;
        this.ppi = ppi;
    }

    float aspect() {
        return (float) width / height;
    }

    /** ikernel's --panel. */
    String spec() {
        return width + "x" + height + "@" + ppi;
    }

    /** gpu-host's --mode. */
    String mode() {
        return width + "x" + height;
    }

    private static java.io.File record(Context c) {
        return new java.io.File(Kernel.home(c), "boot.panel");
    }

    /** The panel the running system booted with; the outer one where none is recorded. */
    static PanelConfig booted(Context c) {
        return Kernel.lines(record(c)).contains(INNER.spec()) ? INNER : OUTER;
    }

    void remember(Context c) {
        try (java.io.FileWriter w = new java.io.FileWriter(record(c))) {
            w.write(spec() + "\n");
        } catch (java.io.IOException e) {
            android.util.Log.w("iDroid", "cannot record the panel", e);
        }
    }

    /** A screen at least 600 dp wide both ways is an unfolded one. */
    static PanelConfig of(Context c) {
        DisplayMetrics m = c.getResources().getDisplayMetrics();
        return Math.min(m.widthPixels, m.heightPixels) / m.density >= 600 ? INNER : OUTER;
    }
}
