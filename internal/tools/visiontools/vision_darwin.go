//go:build darwin

package visiontools

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework Vision -framework CoreGraphics -framework CoreVideo
#import <Foundation/Foundation.h>
#import <Vision/Vision.h>
#import <CoreGraphics/CoreGraphics.h>
#import <CoreVideo/CoreVideo.h>
#include <stdlib.h>
#include <string.h>

// The pixels are Go memory (premultiplied RGBA). The CGImage lives only inside each call.
static CGImageRef omnikitImage(const unsigned char *px, int w, int h, int stride) {
	CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
	CGDataProviderRef dp = CGDataProviderCreateWithData(NULL, px, (size_t)stride * h, NULL);
	CGImageRef img = CGImageCreate(w, h, 8, 32, stride, cs, kCGImageAlphaPremultipliedLast | kCGBitmapByteOrderDefault,
		dp, NULL, false, kCGRenderingIntentDefault);
	CGDataProviderRelease(dp);
	CGColorSpaceRelease(cs);
	return img;
}

static char *omnikitJSON(id obj) {
	NSData *d = [NSJSONSerialization dataWithJSONObject:obj options:0 error:nil];
	if (!d) return strdup("{\"error\":\"json\"}");
	char *out = malloc(d.length + 1);
	memcpy(out, d.bytes, d.length);
	out[d.length] = 0;
	return out;
}

static char *omnikitErr(NSString *m) { return omnikitJSON(@{@"error": m ?: @"unknown error"}); }

// Returns malloc'd JSON: {"error":..} or {"lines":[{t,c,x,y,w,h}]} (normalized boxes, origin bottom-left).
static char *omnikitOCR(const unsigned char *px, int w, int h, int stride, const char *langs, int accurate, int correction) {
	@autoreleasepool {
		CGImageRef img = omnikitImage(px, w, h, stride);
		if (!img) return omnikitErr(@"cannot create image");
		VNRecognizeTextRequest *req = [[VNRecognizeTextRequest alloc] init];
		req.recognitionLevel = accurate ? VNRequestTextRecognitionLevelAccurate : VNRequestTextRecognitionLevelFast;
		req.usesLanguageCorrection = correction ? YES : NO;
		NSString *l = [NSString stringWithUTF8String:langs];
		if (l.length > 0) {
			req.recognitionLanguages = [l componentsSeparatedByString:@","];
		} else if (@available(macOS 13.0, *)) {
			req.automaticallyDetectsLanguage = YES;
		}
		VNImageRequestHandler *hd = [[VNImageRequestHandler alloc] initWithCGImage:img options:@{}];
		NSError *err = nil;
		BOOL ok = [hd performRequests:@[req] error:&err];
		CGImageRelease(img);
		if (!ok) return omnikitErr(err.localizedDescription);
		NSMutableArray *lines = [NSMutableArray array];
		for (VNRecognizedTextObservation *o in req.results) {
			VNRecognizedText *c = [[o topCandidates:1] firstObject];
			if (!c) continue;
			CGRect b = o.boundingBox;
			[lines addObject:@{@"t": c.string, @"c": @(c.confidence), @"x": @(b.origin.x), @"y": @(b.origin.y), @"w": @(b.size.width), @"h": @(b.size.height)}];
		}
		return omnikitJSON(@{@"lines": lines});
	}
}

static char *omnikitOCRLangs(void) {
	@autoreleasepool {
		VNRecognizeTextRequest *req = [[VNRecognizeTextRequest alloc] init];
		req.recognitionLevel = VNRequestTextRecognitionLevelAccurate;
		NSError *err = nil;
		NSArray *l = [req supportedRecognitionLanguagesAndReturnError:&err];
		if (!l) return strdup("");
		return strdup([[l componentsJoinedByString:@"\n"] UTF8String]);
	}
}

static int omnikitAutoLang(void) {
	if (@available(macOS 13.0, *)) return 1;
	return 0;
}

static int omnikitHasForeground(void) {
	if (@available(macOS 14.0, *)) return 1;
	return 0;
}

// Fills out (w*h bytes, alpha 0..255) with the mask of all foreground instances.
// Returns NULL on success (*found = 0 when Vision sees no subject) or a malloc'd error message.
static char *omnikitForeground(const unsigned char *px, int w, int h, int stride, unsigned char *out, int *found) {
	@autoreleasepool {
		*found = 0;
		if (@available(macOS 14.0, *)) {
			CGImageRef img = omnikitImage(px, w, h, stride);
			if (!img) return strdup("cannot create image");
			VNGenerateForegroundInstanceMaskRequest *req = [[VNGenerateForegroundInstanceMaskRequest alloc] init];
			VNImageRequestHandler *hd = [[VNImageRequestHandler alloc] initWithCGImage:img options:@{}];
			NSError *err = nil;
			BOOL ok = [hd performRequests:@[req] error:&err];
			CGImageRelease(img);
			if (!ok) return strdup([(err.localizedDescription ?: @"vision failed") UTF8String]);
			VNInstanceMaskObservation *o = req.results.firstObject;
			if (!o || o.allInstances.count == 0) return NULL;
			CVPixelBufferRef pb = [o generateScaledMaskForImageForInstances:o.allInstances fromRequestHandler:hd error:&err];
			if (!pb) return strdup([(err.localizedDescription ?: @"no mask") UTF8String]);
			CVPixelBufferLockBaseAddress(pb, kCVPixelBufferLock_ReadOnly);
			size_t mw = CVPixelBufferGetWidth(pb), mh = CVPixelBufferGetHeight(pb), bpr = CVPixelBufferGetBytesPerRow(pb);
			OSType fmt = CVPixelBufferGetPixelFormatType(pb);
			const unsigned char *base = CVPixelBufferGetBaseAddress(pb);
			char *res = NULL;
			if (fmt != kCVPixelFormatType_OneComponent32Float && fmt != kCVPixelFormatType_OneComponent8) {
				res = strdup("unexpected mask format");
			} else {
				for (int y = 0; y < h; y++) {
					size_t sy = mh == (size_t)h ? (size_t)y : (size_t)y * mh / h;
					const unsigned char *row = base + sy * bpr;
					for (int x = 0; x < w; x++) {
						size_t sx = mw == (size_t)w ? (size_t)x : (size_t)x * mw / w;
						float v = fmt == kCVPixelFormatType_OneComponent8 ? row[sx] / 255.0f : ((const float *)row)[sx];
						v = v < 0 ? 0 : (v > 1 ? 1 : v);
						out[(size_t)y * w + x] = (unsigned char)(v * 255.0f + 0.5f);
					}
				}
				*found = 1;
			}
			CVPixelBufferUnlockBaseAddress(pb, kCVPixelBufferLock_ReadOnly);
			CVPixelBufferRelease(pb);
			return res;
		}
		return strdup("requires macOS 14");
	}
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"image"
	"strings"
	"unsafe"
)

const (
	ocrEngineName = "Apple Vision"
	bgEngineName  = "macOS Vision"
)

func ocrInfo() OcrEngineInfo {
	cs := C.omnikitOCRLangs()
	defer C.free(unsafe.Pointer(cs))
	var langs []string
	for _, l := range strings.Split(C.GoString(cs), "\n") {
		if l != "" {
			langs = append(langs, l)
		}
	}
	return OcrEngineInfo{Engine: ocrEngineName, Supported: true, Languages: langs, AutoDetect: C.omnikitAutoLang() == 1}
}

func recognize(img image.Image, opts OcrOptions) (*OcrResult, error) {
	rgba := toRGBA(img)
	w, h := rgba.Rect.Dx(), rgba.Rect.Dy()
	langs := C.CString(strings.Join(opts.Languages, ","))
	defer C.free(unsafe.Pointer(langs))
	accurate, corr := C.int(0), C.int(0)
	if opts.Level == "accurate" {
		accurate = 1
	}
	if opts.Correction {
		corr = 1
	}
	cs := C.omnikitOCR((*C.uchar)(unsafe.Pointer(&rgba.Pix[0])), C.int(w), C.int(h), C.int(rgba.Stride), langs, accurate, corr)
	defer C.free(unsafe.Pointer(cs))
	var parsed struct {
		Error string `json:"error"`
		Lines []struct {
			T string  `json:"t"`
			C float64 `json:"c"`
			X float64 `json:"x"`
			Y float64 `json:"y"`
			W float64 `json:"w"`
			H float64 `json:"h"`
		} `json:"lines"`
	}
	if err := json.Unmarshal([]byte(C.GoString(cs)), &parsed); err != nil {
		return nil, err
	}
	if parsed.Error != "" {
		return nil, errors.New(parsed.Error)
	}
	raw := make([]rawLine, len(parsed.Lines))
	for i, l := range parsed.Lines {
		raw[i] = rawLine{Text: l.T, Conf: l.C, X: l.X, Y: l.Y, W: l.W, H: l.H}
	}
	return buildResult(ocrEngineName, w, h, raw), nil
}

func removeBgInfo() RemoveBgEngineInfo {
	if C.omnikitHasForeground() == 1 {
		return RemoveBgEngineInfo{Native: true, Engine: bgEngineName}
	}
	return RemoveBgEngineInfo{}
}

// foregroundMask returns the subject mask (one byte per pixel) of img, or nil when Vision finds no subject.
func foregroundMask(img image.Image) ([]byte, error) {
	if C.omnikitHasForeground() != 1 {
		return nil, errors.New("requires macOS 14")
	}
	rgba := toRGBA(img)
	w, h := rgba.Rect.Dx(), rgba.Rect.Dy()
	mask := make([]byte, w*h)
	var found C.int
	cerr := C.omnikitForeground((*C.uchar)(unsafe.Pointer(&rgba.Pix[0])), C.int(w), C.int(h), C.int(rgba.Stride), (*C.uchar)(unsafe.Pointer(&mask[0])), &found)
	if cerr != nil {
		defer C.free(unsafe.Pointer(cerr))
		return nil, errors.New(C.GoString(cerr))
	}
	if found == 0 {
		return nil, nil
	}
	return mask, nil
}
