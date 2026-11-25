package main

// A minimal Go binding for libElectrobunUI, the Electrobun UI engine's C ABI
// (zig-sdk/ui/capi.zig and zig-sdk/ui/host/electrobun.zig in the 2.0.7 devkit).
// The 2.0.7 Go SDK has no binding of its own: the TypeScript one is
// api/sdks/main/ui/ffi.ts. bundleWGPU ships the library next to Dawn in
// Contents/MacOS, whatever the main process language.

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>

static void* ebui_handle;

static const char* ebui_open(const char* path) {
	ebui_handle = dlopen(path, RTLD_NOW | RTLD_LOCAL);
	return ebui_handle ? NULL : dlerror();
}
static void* ebui_sym(const char* name) { return ebui_handle ? dlsym(ebui_handle, name) : NULL; }
// libNativeWrapper is already loaded by libElectrobunCore.
static void* ebui_global_sym(const char* name) { return dlsym(RTLD_DEFAULT, name); }

static uint32_t ebui_call_u32_ret(void* f) { return ((uint32_t (*)(void))f)(); }
static void ebui_call_u32(void* f, uint32_t a) { ((void (*)(uint32_t))f)(a); }
static void ebui_call_u32_bool(void* f, uint32_t a, bool b) { ((void (*)(uint32_t, bool))f)(a, b); }
static uint64_t ebui_call_u32_u64ret(void* f, uint32_t a) { return ((uint64_t (*)(uint32_t))f)(a); }
static bool ebui_call_attach(void* f, uint32_t id, void* view, const char* dawn) {
	return ((bool (*)(uint32_t, void*, const char*))f)(id, view, dawn);
}
static size_t ebui_call_u32_str_ret(void* f, uint32_t id, const char* s, size_t n) {
	return ((size_t (*)(uint32_t, const char*, size_t))f)(id, s, n);
}
static void ebui_call_u32_str(void* f, uint32_t id, const char* s, size_t n) {
	((void (*)(uint32_t, const char*, size_t))f)(id, s, n);
}
static bool ebui_call_append(void* f, uint32_t id, uint32_t parent, const char* s, size_t n) {
	return ((bool (*)(uint32_t, uint32_t, const char*, size_t))f)(id, parent, s, n);
}
static void ebui_call_ptr_bool(void* f, void* p, bool b) { ((void (*)(void*, bool))f)(p, b); }
static bool ebui_call_u32_boolret(void* f, uint32_t a) { return ((bool (*)(uint32_t))f)(a); }
static bool ebui_call_pixel(void* f, uint32_t id, float x, float y, uint8_t* out) {
	return ((bool (*)(uint32_t, float, float, uint8_t*))f)(id, x, y, out);
}
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"time"
	"unsafe"
)

type ebuiLib struct {
	create, destroy, setTransparent, setBaseDir, addStylesheet, appendHTML,
	attach, detach, hostFrames, requestFrame, setDark unsafe.Pointer
	requestCapture, captureReady, capturePixel unsafe.Pointer
	// libNativeWrapper: what GpuWindow does for a transparent window's view
	setAlphaBlending unsafe.Pointer
}

var ebui *ebuiLib

func loadEBUI(path string) error {
	if ebui != nil {
		return nil
	}
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	if msg := C.ebui_open(cpath); msg != nil {
		return fmt.Errorf("dlopen %s: %s", path, C.GoString(msg))
	}
	l := &ebuiLib{}
	for name, dst := range map[string]*unsafe.Pointer{
		"ebui_create": &l.create, "ebui_destroy": &l.destroy, "ebui_set_transparent": &l.setTransparent,
		"ebui_set_base_dir": &l.setBaseDir, "ebui_add_stylesheet": &l.addStylesheet,
		"ebui_append_html": &l.appendHTML, "ebui_attach_wgpu_view": &l.attach, "ebui_detach_view": &l.detach,
		"ebui_host_frames": &l.hostFrames, "ebui_request_frame": &l.requestFrame, "ebui_set_dark": &l.setDark,
		"ebui_request_capture": &l.requestCapture, "ebui_capture_ready": &l.captureReady, "ebui_capture_pixel": &l.capturePixel,
	} {
		cname := C.CString(name)
		*dst = C.ebui_sym(cname)
		C.free(unsafe.Pointer(cname))
		if *dst == nil {
			return fmt.Errorf("libElectrobunUI: missing %s", name)
		}
	}
	cname := C.CString("wgpuViewSetAlphaBlending")
	l.setAlphaBlending = C.ebui_global_sym(cname)
	C.free(unsafe.Pointer(cname))
	ebui = l
	return nil
}

func cbytes(s string) (*C.char, C.size_t, func()) {
	p := C.CString(s)
	return p, C.size_t(len(s)), func() { C.free(unsafe.Pointer(p)) }
}

// uiInstance is one UI document mounted in one WGPU view.
type uiInstance struct{ id uint32 }

func newUI(transparent bool, baseDir string) (*uiInstance, error) {
	id := uint32(C.ebui_call_u32_ret(ebui.create))
	if id == 0 {
		return nil, errors.New("ebui_create failed")
	}
	// before attaching: the host picks how to present from it at the first frame
	if transparent {
		C.ebui_call_u32_bool(ebui.setTransparent, C.uint32_t(id), true)
	}
	if baseDir != "" {
		p, n, free := cbytes(baseDir)
		C.ebui_call_u32_str(ebui.setBaseDir, C.uint32_t(id), p, n)
		free()
	}
	return &uiInstance{id: id}, nil
}

func (u *uiInstance) addStylesheet(css string) error {
	p, n, free := cbytes(css)
	defer free()
	if C.ebui_call_u32_str_ret(ebui.addStylesheet, C.uint32_t(u.id), p, n) == 0 {
		return errors.New("ebui_add_stylesheet failed")
	}
	return nil
}

// appendHTML parses html into the body.
func (u *uiInstance) appendHTML(html string) error {
	p, n, free := cbytes(html)
	defer free()
	if !C.ebui_call_append(ebui.appendHTML, C.uint32_t(u.id), 0, p, n) {
		return errors.New("ebui_append_html failed")
	}
	return nil
}

func (u *uiInstance) setDark(dark bool) {
	C.ebui_call_u32_bool(ebui.setDark, C.uint32_t(u.id), C.bool(dark))
}

// attach renders the document into the WGPU view (an AbstractView*). It runs the
// attach on the main thread itself and returns when it is done; the first attach
// in a process loads Dawn and creates the device.
func (u *uiInstance) attach(view unsafe.Pointer, dawnPath string) error {
	p := C.CString(dawnPath)
	defer C.free(unsafe.Pointer(p))
	if !C.ebui_call_attach(ebui.attach, C.uint32_t(u.id), view, p) {
		return errors.New("ebui_attach_wgpu_view failed")
	}
	return nil
}

// frames is the number of frames presented to the view so far.
func (u *uiInstance) frames() uint64 {
	return uint64(C.ebui_call_u32_u64ret(ebui.hostFrames, C.uint32_t(u.id)))
}

func (u *uiInstance) requestFrame() { C.ebui_call_u32(ebui.requestFrame, C.uint32_t(u.id)) }

// capture reads the next presented frame back: premultiplied RGBA at scale x
// the CSS size (the test hook UI.pixel uses, one pixel at a time).
func (u *uiInstance) capture(w, h, scale int, timeout time.Duration) (*image.RGBA, error) {
	C.ebui_call_u32(ebui.requestCapture, C.uint32_t(u.id))
	deadline := time.Now().Add(timeout)
	for !C.ebui_call_u32_boolret(ebui.captureReady, C.uint32_t(u.id)) {
		if time.Now().After(deadline) {
			return nil, errors.New("capture not ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	img := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	var px [4]C.uint8_t
	for y := 0; y < h*scale; y++ {
		for x := 0; x < w*scale; x++ {
			fx := (float64(x) + 0.5) / float64(scale)
			fy := (float64(y) + 0.5) / float64(scale)
			if C.ebui_call_pixel(ebui.capturePixel, C.uint32_t(u.id), C.float(fx), C.float(fy), &px[0]) {
				i := img.PixOffset(x, y)
				img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(px[0]), uint8(px[1]), uint8(px[2]), uint8(px[3])
			}
		}
	}
	return img, nil
}

func (u *uiInstance) destroy() {
	C.ebui_call_u32(ebui.detach, C.uint32_t(u.id))
	C.ebui_call_u32(ebui.destroy, C.uint32_t(u.id))
}

func setViewAlphaBlending(view unsafe.Pointer, on bool) {
	if ebui.setAlphaBlending != nil {
		C.ebui_call_ptr_bool(ebui.setAlphaBlending, view, C.bool(on))
	}
}
