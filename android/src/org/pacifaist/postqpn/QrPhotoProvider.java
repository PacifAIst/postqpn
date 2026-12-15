// SPDX-License-Identifier: MIT

package org.pacifaist.postqpn;

import android.content.ContentProvider;
import android.content.ContentValues;
import android.content.Context;
import android.database.Cursor;
import android.database.MatrixCursor;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;

import java.io.File;
import java.io.FileNotFoundException;

/**
 * Lets the phone's camera app write the photo of a QR code into this app's
 * private cache (Scan QR), without the camera permission: the app asks the
 * camera app to take the picture (ACTION_IMAGE_CAPTURE) and grants it write
 * access to exactly one file, through this provider. Not exported; it
 * serves only content://APP.qrphoto/scan.jpg. (The usual helper,
 * androidx.core FileProvider, is not available: the app is built without
 * Gradle and AndroidX.)
 */
public final class QrPhotoProvider extends ContentProvider {
    private static final String NAME = "scan.jpg";

    static Uri uri(Context c) {
        return Uri.parse("content://" + c.getPackageName() + ".qrphoto/" + NAME);
    }

    static File file(Context c) {
        File dir = new File(c.getCacheDir(), "qr");
        dir.mkdirs();
        return new File(dir, NAME);
    }

    @Override
    public boolean onCreate() {
        return true;
    }

    @Override
    public ParcelFileDescriptor openFile(Uri uri, String mode) throws FileNotFoundException {
        if (!("/" + NAME).equals(uri.getPath())) {
            throw new FileNotFoundException(uri.toString());
        }
        return ParcelFileDescriptor.open(file(getContext()), ParcelFileDescriptor.parseMode(mode));
    }

    @Override
    public Cursor query(Uri uri, String[] projection, String selection, String[] args, String sort) {
        // Some camera apps ask for the name and size before writing.
        String[] cols = projection != null ? projection : new String[] {OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE};
        MatrixCursor c = new MatrixCursor(cols, 1);
        Object[] row = new Object[cols.length];
        for (int i = 0; i < cols.length; i++) {
            if (OpenableColumns.DISPLAY_NAME.equals(cols[i])) {
                row[i] = NAME;
            } else if (OpenableColumns.SIZE.equals(cols[i])) {
                row[i] = file(getContext()).length();
            }
        }
        c.addRow(row);
        return c;
    }

    @Override
    public String getType(Uri uri) {
        return "image/jpeg";
    }

    @Override
    public Uri insert(Uri uri, ContentValues values) {
        return null;
    }

    @Override
    public int delete(Uri uri, String selection, String[] args) {
        return 0;
    }

    @Override
    public int update(Uri uri, ContentValues values, String selection, String[] args) {
        return 0;
    }
}
