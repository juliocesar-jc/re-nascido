package save

import (
	"bytes"
	"math"
)

// The decrypted stream is a list of named objects. An object is its number of fields and its class; a field is its
// name and one of: an object (type 0x11), a text (0x0f, UTF-16), a number or true/false (type, size, value at a
// multiple of its size) or a list of numbers or of objects. Everything stands at a multiple of 4, and what fills the
// holes is kept, so a save that was not changed is written back byte by byte.

const (
	tText   = 0x0f
	tObject = 0x11
	list    = 0xffffffff
	tEnum   = 1
)

type object struct {
	class  uint32
	fields []*member
}

type member struct {
	name, kind, size uint32
	list             bool
	objects          uint32 // in a list: 1 = it is one of objects
	pad              []byte // before the value
	raw              []byte // the value: a number, a text or a list of numbers, with what fills its last 4 bytes
	n                uint32 // how many characters, or numbers in the list
	child            []*object
}

type reader struct {
	b   []byte
	at  int
	bad bool
}

func (r *reader) take(n int) []byte {
	if n < 0 || n > len(r.b)-r.at {
		r.bad = true
	}
	if r.bad {
		return nil
	}
	r.at += n
	return r.b[r.at-n : r.at : r.at]
}

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return le.Uint32(b)
	}
	return 0
}

// upTo is what fills the hole before the next multiple of n.
func upTo(at int, n uint32) int {
	if n < 4 {
		n = 4
	}
	return -at & (int(n) - 1)
}

func (r *reader) object(depth int) *object {
	n := r.u32()
	o := &object{class: r.u32()}
	if n > 4096 || depth > 16 {
		r.bad = true
	}
	for i := uint32(0); i < n && !r.bad; i++ {
		o.fields = append(o.fields, r.field(depth))
	}
	return o
}

func (r *reader) field(depth int) *member {
	f := &member{name: r.u32(), kind: r.u32()}
	if f.kind == list {
		f.list, f.kind, f.size, f.n, f.objects = true, r.u32(), r.u32(), r.u32(), r.u32()
	} else if f.kind == tText {
		f.size, f.n = 2, r.u32()
	} else if f.kind != tObject {
		f.size, f.n = r.u32(), 1
	}
	switch {
	case f.kind == tObject && !f.list:
		f.child = []*object{r.object(depth + 1)}
	case f.objects == 1:
		for i := uint32(0); i < f.n && !r.bad; i++ {
			f.child = append(f.child, r.object(depth+1))
		}
	case f.objects != 0 || f.size == 0 || f.size > 16 || f.size&(f.size-1) != 0 || f.n > math.MaxInt32/16:
		r.bad = true
	default:
		if f.n > 0 {
			f.pad = r.take(upTo(r.at, f.size))
		}
		f.raw = r.take((int(f.n*f.size) + 3) &^ 3)
	}
	return f
}

type writer struct{ bytes.Buffer }

func (w *writer) u32(v ...uint32) {
	for _, x := range v {
		w.Write(le.AppendUint32(nil, x))
	}
}

func (w *writer) object(o *object) {
	w.u32(uint32(len(o.fields)), o.class)
	for _, f := range o.fields {
		w.u32(f.name)
		switch {
		case f.list:
			w.u32(list, f.kind, f.size, f.n, f.objects)
		case f.kind == tText:
			w.u32(f.kind, f.n)
		case f.kind == tObject:
			w.u32(f.kind)
		default:
			w.u32(f.kind, f.size)
		}
		if f.child != nil {
			for _, c := range f.child {
				w.object(c)
			}
			continue
		}
		if f.n > 0 {
			hole := upTo(w.Len(), f.size)
			if len(f.pad) != hole {
				f.pad = make([]byte, hole)
			}
			w.Write(f.pad)
		}
		w.Write(f.raw)
	}
}

type entry struct {
	name uint32
	o    *object
}

// parse reads the whole stream; false when any of it is not what is known.
func parse(b []byte) (all []entry, ok bool) {
	r := &reader{b: b}
	for r.at < len(b) && !r.bad {
		all = append(all, entry{r.u32(), r.object(0)})
	}
	return all, !r.bad && bytes.Equal(join(all), b)
}

func join(all []entry) []byte {
	var w writer
	for _, e := range all {
		w.u32(e.name)
		w.object(e.o)
	}
	return w.Bytes()
}

func (o *object) get(name string) *member {
	h := murmur([]byte(name))
	for _, f := range o.fields {
		if f.name == h {
			return f
		}
	}
	return nil
}

// each calls f on every object of the class.
func each(all []entry, class uint32, f func(*object)) {
	var walk func(*object)
	walk = func(o *object) {
		if o.class == class {
			f(o)
		}
		for _, x := range o.fields {
			for _, c := range x.child {
				walk(c)
			}
		}
	}
	for _, e := range all {
		walk(e.o)
	}
}
