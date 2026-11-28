// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.RectF;
import android.view.View;

/** Small drawings for the screen, without a chart library. */
final class Charts {
    static final int DOWN = Color.rgb(0x0B, 0x3D, 0x5C);
    static final int UP = Color.rgb(0x2E, 0xA8, 0x9A);
    static final int TRACK = Color.rgb(0xE3, 0xE8, 0xEC);
    static final int MUTED = Color.rgb(0x5B, 0x66, 0x70);

    private Charts() {
    }

    /** One or two horizontal bars, each a fraction from 0 to 1. */
    static final class Bars extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final RectF r = new RectF();
        private float[] values = new float[0];
        private int[] colors = new int[0];

        Bars(Context c) {
            super(c);
        }

        void set(float[] v, int[] c) {
            values = v;
            colors = c;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            int n = Math.max(1, values.length);
            float gap = getHeight() * 0.2f / n;
            float h = (getHeight() - gap * (n - 1)) / n;
            float rad = h / 2;
            for (int i = 0; i < values.length; i++) {
                float top = i * (h + gap);
                paint.setColor(TRACK);
                r.set(0, top, getWidth(), top + h);
                canvas.drawRoundRect(r, rad, rad, paint);
                float f = Math.max(0f, Math.min(1f, values[i]));
                if (f > 0) {
                    paint.setColor(colors[i]);
                    r.set(0, top, Math.max(h, getWidth() * f), top + h);
                    canvas.drawRoundRect(r, rad, rad, paint);
                }
            }
        }
    }

    /**
     * Top: download and upload speed over the last two minutes (two lines).
     * Bottom: data used on each day of this month (bars).
     */
    static final class Graph extends View {
        private final Paint line = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint fill = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Paint text = new Paint(Paint.ANTI_ALIAS_FLAG);
        private final Path path = new Path();
        private long[][] speed = new long[][] {new long[0], new long[0]};
        private long[] days = new long[0];
        private int today = 1;

        Graph(Context c) {
            super(c);
            line.setStyle(Paint.Style.STROKE);
            line.setStrokeWidth(3f * getResources().getDisplayMetrics().density / 2);
            text.setColor(MUTED);
            text.setTextSize(11 * getResources().getDisplayMetrics().scaledDensity);
        }

        void set(long[][] s, long[] d, int day) {
            speed = s;
            days = d;
            today = day;
            invalidate();
        }

        @Override
        protected void onDraw(Canvas canvas) {
            float w = getWidth();
            float label = text.getTextSize() * 1.4f;
            float half = getHeight() / 2f;
            // Speed lines.
            long max = 1;
            for (long[] s : speed) {
                for (long v : s) {
                    max = Math.max(max, v);
                }
            }
            canvas.drawText("Speed, last 2 minutes (max " + Stats.speed(max) + ")", 0, text.getTextSize(), text);
            float top = label;
            float bottom = half - 6;
            fill.setColor(TRACK);
            canvas.drawRect(0, bottom, w, bottom + 1, fill);
            int[] colors = {DOWN, UP};
            for (int k = 0; k < speed.length; k++) {
                long[] s = speed[k];
                if (s.length < 2) {
                    continue;
                }
                path.reset();
                for (int i = 0; i < s.length; i++) {
                    float x = w * i / (s.length - 1);
                    float y = bottom - (bottom - top) * s[i] / max;
                    if (i == 0) {
                        path.moveTo(x, y);
                    } else {
                        path.lineTo(x, y);
                    }
                }
                line.setColor(colors[k]);
                canvas.drawPath(path, line);
            }
            // Daily usage bars.
            long dmax = 1;
            for (long v : days) {
                dmax = Math.max(dmax, v);
            }
            canvas.drawText("Data per day this month (max " + Stats.gb(dmax) + ")", 0, half + text.getTextSize() + 4, text);
            float btop = half + label + 4;
            float bbottom = getHeight() - 2;
            int n = Math.max(1, days.length);
            float slot = w / n;
            for (int i = 0; i < days.length; i++) {
                float h = (bbottom - btop) * days[i] / dmax;
                fill.setColor(i + 1 == today ? UP : DOWN);
                canvas.drawRect(i * slot + slot * 0.15f, bbottom - Math.max(1, h), (i + 1) * slot - slot * 0.15f, bbottom, fill);
            }
        }
    }
}
