// SPDX-License-Identifier: GPL-3.0-or-later

package dev.idroid.panel;

/**
 * The iPhone Duo's two panels, as iOS scans them out: the outer upright, the inner on its side
 * (its top is the picture's left edge), so that what is shown of it is turned a quarter to the
 * right. iOS draws the inner at 2007 x 2853 and its display scales that to the glass.
 */
enum PanelConfig {
    OUTER(1398, 2034, 460, false), INNER(2007, 2853, 430, true);

    /** Of the picture iOS gives, before it is turned. */
    final int width, height, ppi;
    /** Shown turned a quarter to the right. */
    final boolean turned;

    PanelConfig(int width, int height, int ppi, boolean turned) {
        this.width = width;
        this.height = height;
        this.ppi = ppi;
        this.turned = turned;
    }

    /** Width over height, as it is shown. */
    float aspect() {
        return turned ? (float) height / width : (float) width / height;
    }

    /** ikernel's --panel: the outer one; it knows the inner. */
    static String spec() {
        return OUTER.width + "x" + OUTER.height + "@" + OUTER.ppi;
    }

    /**
     * gpu-host's --mode: the one size of the pictures it hands over, whichever panel's they are.
     * The inner's, the larger: the layer gives the outer's its shape back.
     */
    static String mode() {
        return INNER.width + "x" + INNER.height;
    }

    // A touch goes to iOS where it is on the panel as it is shown: iOS knows that the inner panel
    // lies on its side and turns the touches itself (tools/fwprep/cache.go, DisplayRotation).
    float x(float shownX, float shownY) {
        return shownX;
    }

    float y(float shownX, float shownY) {
        return shownY;
    }
}
