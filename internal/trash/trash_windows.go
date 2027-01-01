package trash

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell's IFileOperation is the only way to the Recycle Bin that can tell
// beforehand whether a file will get there. On its own it deletes a file it
// cannot recycle permanently and reports success, even with
// FOF_WANTNUKEWARNING (measured with paths of 260+ characters, #82). So every
// deletion passes a progress sink, whose PreDeleteItem stops the operation
// unless the shell says it will recycle the item.

var (
	procCoCreateInstance            = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	procSHCreateItemFromParsingName = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")

	clsidFileOperation = windows.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidIFileOperation  = windows.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13, Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidIShellItem      = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
)

const (
	clsctxAll = 0x17

	fofSilent           = 0x0004
	fofNoConfirmation   = 0x0010
	fofAllowUndo        = 0x0040
	fofNoErrorUI        = 0x0400
	fofxRecycleOnDelete = 0x00080000

	tsfDeleteRecycleIfPossible = 0x80

	eAbort = 0x80004004

	// Vtable slots of the COM methods used.
	slotRelease           = 2  // IUnknown
	slotSetOperationFlags = 5  // IFileOperation ...
	slotDeleteItem        = 18 //
	slotPerformOperations = 21 //
)

// comObject is a COM interface pointer's target: a pointer to its vtable.
type comObject struct{ vtable *[22]uintptr }

func (o *comObject) call(slot int, args ...uintptr) uint32 {
	hr, _, _ := syscall.SyscallN(o.vtable[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return uint32(hr)
}

// IFileOperationProgressSink methods.
const (
	sinkQueryInterface = 0
	sinkAddRef         = 1
	sinkRelease        = 2
	sinkPreDeleteItem  = 11
	sinkMethods        = 19
)

// recycleSink is an IFileOperationProgressSink that lets only recycling
// through. It holds no state, so one instance serves every operation and its
// reference count does not matter. (Callbacks made by syscall.NewCallback are
// never freed: make them once.)
type recycleSink struct{ vtable *[sinkMethods]uintptr }

var newSink = sync.OnceValue(func() *recycleSink {
	// The other methods take more arguments than the callback declares; on
	// amd64 and arm64 the caller cleans the stack, so they can be ignored.
	ok := syscall.NewCallback(func(uintptr) uintptr { return 0 })
	count := syscall.NewCallback(func(uintptr) uintptr { return 1 })
	var vtable [sinkMethods]uintptr
	for i := range vtable {
		vtable[i] = ok
	}
	vtable[sinkQueryInterface] = syscall.NewCallback(func(this, _ uintptr, out *uintptr) uintptr {
		*out = this
		return 0
	})
	vtable[sinkAddRef], vtable[sinkRelease] = count, count
	vtable[sinkPreDeleteItem] = syscall.NewCallback(func(_, flags, _ uintptr) uintptr {
		if flags&tsfDeleteRecycleIfPossible == 0 {
			return eAbort
		}
		return 0
	})
	return &recycleSink{vtable: &vtable}
})

func recycle(path string) error {
	// Checked here: the shell reports a missing file by a bare HRESULT.
	if _, err := os.Lstat(path); err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		return err
	}

	// IFileOperation needs a single-threaded apartment.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE (already initialized on this thread) comes as an error and needs
	// its CoUninitialize too.
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err != nil && !errors.Is(err, syscall.Errno(windows.S_FALSE)) {
		return fmt.Errorf("initialize COM: %w", err)
	}
	defer windows.CoUninitialize()

	var op *comObject
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOperation)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIFileOperation)), uintptr(unsafe.Pointer(&op))); uint32(hr) != 0 {
		return hresultError("create the file operation", uint32(hr))
	}
	defer op.call(slotRelease)
	if hr := op.call(slotSetOperationFlags, fofSilent|fofNoConfirmation|fofAllowUndo|fofNoErrorUI|fofxRecycleOnDelete); hr != 0 {
		return hresultError("set the operation flags", hr)
	}
	var item *comObject
	if hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item))); uint32(hr) != 0 {
		return hresultError("open the file", uint32(hr))
	}
	defer item.call(slotRelease)
	if hr := op.call(slotDeleteItem, uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(newSink()))); hr != 0 {
		return hresultError("queue the deletion", hr)
	}
	hr := op.call(slotPerformOperations)
	if hr == eAbort {
		return ErrNotRecyclable
	}
	// The result does not tell a refused deletion (a file in use gives S_OK):
	// the disk does.
	if _, err := os.Lstat(path); err == nil {
		if hr != 0 {
			return hresultError("recycle", hr)
		}
		return errors.New("the file is in use by another program")
	}
	return nil
}

func hresultError(step string, hr uint32) error {
	return fmt.Errorf("%s: %w (0x%08x)", step, syscall.Errno(hr), hr)
}
