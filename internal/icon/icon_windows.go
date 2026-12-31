package icon

import (
	"bytes"
	"image"
	"image/png"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32   = windows.NewLazySystemDLL("ole32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	gdi32   = windows.NewLazySystemDLL("gdi32.dll")

	oleStart   = ole32.NewProc("OleInitialize")
	oleEnd     = ole32.NewProc("OleUninitialize")
	knownItem  = shell32.NewProc("SHGetKnownFolderItem")
	itemOf     = shell32.NewProc("SHCreateItemFromParsingName")
	countIcons = shell32.NewProc("ExtractIconExW")
	getObject  = gdi32.NewProc("GetObjectW")
	getBits    = gdi32.NewProc("GetDIBits")
	newDC      = gdi32.NewProc("CreateCompatibleDC")
	endDC      = gdi32.NewProc("DeleteDC")
	endObject  = gdi32.NewProc("DeleteObject")

	appsFolder = guid("{1E87508D-89C2-42F0-8A7E-645A0F50CA58}") // what the start menu holds, also apps of the Store
	shellItem  = guid("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
	enumItems  = guid("{94F60519-2850-4924-AA5A-D15E84868039}")
	enumerator = guid("{70629033-E363-4A28-A567-0DB78006E6D7}")
	painter    = guid("{BCC18B79-BA16-442F-80C4-8A59C30C463B}") // IShellItemImageFactory
)

func guid(s string) *windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return &g
}

// object is a COM object: a pointer to the table of its methods.
type object struct{ table *[16]uintptr }

const query, release = 0, 2

func (o *object) call(method int, args ...uintptr) bool {
	r, _, _ := syscall.SyscallN(o.table[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r == 0
}

func com(f func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if r, _, _ := oleStart.Call(0); int32(r) < 0 {
		return
	}
	defer oleEnd.Call()
	f()
}

// apps lists what the start menu holds, with the icons it shows there.
func apps(use func([]app)) {
	com(func() {
		var folder, list *object
		if r, _, _ := knownItem.Call(uintptr(unsafe.Pointer(appsFolder)), 0, 0, uintptr(unsafe.Pointer(shellItem)), uintptr(unsafe.Pointer(&folder))); r != 0 || folder == nil {
			use(nil)
			return
		}
		defer folder.call(release)
		const bind, next, getName = 3, 3, 5
		if !folder.call(bind, 0, uintptr(unsafe.Pointer(enumItems)), uintptr(unsafe.Pointer(enumerator)), uintptr(unsafe.Pointer(&list))) || list == nil {
			use(nil)
			return
		}
		defer list.call(release)
		var out []app
		for len(out) < 5000 {
			var item *object
			var n uint32
			if !list.call(next, 1, uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&n))) || n == 0 || item == nil {
				break
			}
			defer item.call(release)
			var name *uint16
			if item.call(getName, 0, uintptr(unsafe.Pointer(&name))) && name != nil {
				out = append(out, app{windows.UTF16PtrToString(name), func() []byte { return paint(item) }})
				windows.CoTaskMemFree(unsafe.Pointer(name))
			}
		}
		use(out)
	})
}

// ofFile gives the icon of a program, but not the one that Windows shows for
// programs without any.
func ofFile(name string) (out []byte) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil
	}
	if n, _, _ := countIcons.Call(uintptr(unsafe.Pointer(p)), ^uintptr(0), 0, 0, 0); n == 0 {
		return nil
	}
	com(func() {
		var item *object
		if r, _, _ := itemOf.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(shellItem)), uintptr(unsafe.Pointer(&item))); r != 0 || item == nil {
			return
		}
		defer item.call(release)
		out = paint(item)
	})
	return out
}

func paint(item *object) []byte {
	var p *object
	if !item.call(query, uintptr(unsafe.Pointer(painter)), uintptr(unsafe.Pointer(&p))) || p == nil {
		return nil
	}
	defer p.call(release)
	const getImage, iconOnly = 3, 4
	var bmp uintptr
	size := uintptr(Side | Side<<32) // a SIZE, which goes in one register
	if !p.call(getImage, size, iconOnly, uintptr(unsafe.Pointer(&bmp))) || bmp == 0 {
		return nil
	}
	defer endObject.Call(bmp)
	return bits(bmp)
}

func bits(bmp uintptr) []byte {
	var b struct {
		kind, width, height, line int32
		planes, depth             uint16
		bits                      uintptr
	}
	if n, _, _ := getObject.Call(bmp, unsafe.Sizeof(b), uintptr(unsafe.Pointer(&b))); n == 0 || b.width <= 0 || b.height <= 0 || b.width > mostPix || b.height > mostPix {
		return nil
	}
	head := struct {
		size          uint32
		width, height int32
		planes, depth uint16
		rest          [6]uint32
	}{size: 40, width: b.width, height: -b.height, planes: 1, depth: 32} // from the top
	m := image.NewRGBA(image.Rect(0, 0, int(b.width), int(b.height)))
	dc, _, _ := newDC.Call(0)
	defer endDC.Call(dc)
	if n, _, _ := getBits.Call(dc, bmp, 0, uintptr(b.height), uintptr(unsafe.Pointer(&m.Pix[0])), uintptr(unsafe.Pointer(&head)), 0); n == 0 {
		return nil
	}
	clear := true
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+2] = m.Pix[i+2], m.Pix[i]
		clear = clear && m.Pix[i+3] == 0
	}
	if clear { // an old icon, which says nothing about how solid it is
		for i := 3; i < len(m.Pix); i += 4 {
			m.Pix[i] = 255
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, m) != nil {
		return nil
	}
	return out.Bytes()
}
