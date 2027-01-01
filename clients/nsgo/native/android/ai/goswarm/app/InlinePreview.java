package ai.goswarm.app;

import android.view.View;
import android.view.ViewGroup;
import android.webkit.WebView;
import dev.oneo.nsgo.NsgoView;

final class InlinePreview {
    private InlinePreview() {}

    static void register(NsgoView root) {
        root.handle("goswarm.prepare-inline-preview", (data, reply) -> {
            prepare(root, false);
            reply.resolve(null);
        });
    }

    // A clipped WebView in a long translated chat can lose visible tiles.
    // Keep tiles only for mounted inline previews, never for full-page browsers.
    private static void prepare(View view, boolean inline) {
        if (view instanceof WebView) {
            if (inline) {
                android.webkit.WebSettings settings = ((WebView) view).getSettings();
                if (!settings.getOffscreenPreRaster()) settings.setOffscreenPreRaster(true);
            }
            return;
        }
        if (!(view instanceof ViewGroup)) return;
        ViewGroup group = (ViewGroup) view;
        inline |= "visualization-webview".equals(view.getTag());
        for (int i = 0; i < group.getChildCount(); i++) {
            prepare(group.getChildAt(i), inline);
        }
    }
}
