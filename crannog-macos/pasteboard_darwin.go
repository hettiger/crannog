//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#import <AppKit/AppKit.h>
#include <stdlib.h>
#include <string.h>

// copyData copies data into a buffer the caller frees.
static void *copyData(NSData *data, size_t *len) {
	*len = data.length;
	void *buf = malloc(data.length > 0 ? data.length : 1);
	if (buf != NULL) {
		memcpy(buf, data.bytes, data.length);
	}
	return buf;
}

// readFiles returns the paths of the files on the general pasteboard,
// each ended by NUL, or NULL if there are none. gone counts the files
// that no longer exist.
static void *readFiles(size_t *len, int *gone) {
	@autoreleasepool {
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		NSArray<NSURL *> *urls = [pb readObjectsForClasses:@[[NSURL class]]
			options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
		NSMutableData *out = [NSMutableData data];
		*gone = 0;
		for (NSURL *url in urls) {
			// The Finder puts file reference URLs, which name no path.
			NSURL *u = url.filePathURL;
			if (u == nil) {
				(*gone)++;
				continue;
			}
			const char *p = u.fileSystemRepresentation;
			[out appendBytes:p length:strlen(p) + 1];
		}
		if (out.length == 0) {
			return NULL;
		}
		return copyData(out, len);
	}
}

// readPNG returns the image on the general pasteboard as PNG, or NULL if
// there is none. PNG stays as it is; AppKit converts other formats.
static void *readPNG(size_t *len) {
	@autoreleasepool {
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		NSData *png = [pb dataForType:NSPasteboardTypePNG];
		if (png == nil) {
			NSImage *image = [[NSImage alloc] initWithPasteboard:pb];
			NSData *tiff = image.TIFFRepresentation;
			if (tiff == nil) {
				return NULL;
			}
			NSBitmapImageRep *rep = [NSBitmapImageRep imageRepWithData:tiff];
			png = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
		}
		if (png.length == 0) {
			return NULL;
		}
		return copyData(png, len);
	}
}
*/
import "C"

import (
	"bytes"
	"errors"
	"strings"
	"unsafe"

	"github.com/hettiger/crannog/internal/macos"
)

// readPasteboard reads the files on the clipboard, or else its image,
// through AppKit.
func readPasteboard() (macos.Pasteboard, error) {
	var n C.size_t
	var gone C.int
	if buf := C.readFiles(&n, &gone); buf != nil || gone > 0 {
		data := take(buf, n)
		if gone > 0 {
			return macos.Pasteboard{}, errors.New("a file on the clipboard no longer exists")
		}
		return macos.Pasteboard{Files: strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")}, nil
	}
	buf := C.readPNG(&n)
	if buf == nil {
		return macos.Pasteboard{}, nil
	}
	return macos.Pasteboard{PNG: take(buf, n)}, nil
}

// take copies a buffer of the C code and frees it.
func take(buf unsafe.Pointer, n C.size_t) []byte {
	if buf == nil {
		return nil
	}
	defer C.free(buf)
	return bytes.Clone(unsafe.Slice((*byte)(buf), int(n)))
}
