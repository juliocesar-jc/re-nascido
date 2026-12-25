// Package win has the little that calling Windows' COM objects from Go needs.
package win

import (
	"fmt"
	"math"
	"syscall"
	"unsafe"
)

// Object is a COM object: its first word points at its table of functions.
type Object struct{ table *[128]uintptr }

type GUID struct {
	A    uint32
	B, C uint16
	D    [8]byte
}

// Call runs function number n of the object. The arguments may be pointers turned into uintptr in the call itself.
//
//go:uintptrescapes
func (o *Object) Call(n int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.table[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

// Try is Call for functions that return an HRESULT.
//
//go:uintptrescapes
func (o *Object) Try(n int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.table[n], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return Result(r)
}

// Query asks for another interface of the same object.
func (o *Object) Query(id *GUID) (*Object, error) {
	var p *Object
	err := o.Try(0, uintptr(unsafe.Pointer(id)), uintptr(unsafe.Pointer(&p)))
	return p, err
}

func (o *Object) Release() {
	if o != nil {
		o.Call(2)
	}
}

// Error is a failed HRESULT.
type Error uint32

func (e Error) Error() string { return fmt.Sprintf("Windows error 0x%08X", uint32(e)) }

func Result(r uintptr) error {
	if int32(r) < 0 {
		return Error(uint32(r))
	}
	return nil
}

// F passes a float: Go puts the first arguments in both kinds of register, as Windows expects.
func F(v float32) uintptr { return uintptr(math.Float32bits(v)) }

// P passes two floats that Windows takes as one value (a point or a size).
func P(x, y float32) uintptr {
	return uintptr(uint64(math.Float32bits(x)) | uint64(math.Float32bits(y))<<32)
}

// U passes two whole numbers that Windows takes as one value.
func U(x, y uint32) uintptr { return uintptr(uint64(x) | uint64(y)<<32) }
