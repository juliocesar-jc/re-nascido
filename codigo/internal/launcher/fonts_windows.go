package launcher

import (
	"embed"
	"unsafe"

	"renascido/internal/gz"
	"renascido/internal/win"
)

// The letters of the launcher, free fonts close to the ones of the Resident Evil Requiem menus: Cutive for ITC American
// Typewriter, Saira for Kairos Sans, Hind for Neue Frutiger and Special Elite for the worn type of the logo. They are
// inside the program (licences beside them) and are read from memory: nothing is installed in Windows.
//
//go:embed fonts/*.ttf.gz
var fontFiles embed.FS

const (
	menuFont  = "Cutive"
	titleFont = "Saira" // semi condensed
	bodyFont  = "Hind"
	wornFont  = "Special Elite"
)

// capital is the height of a capital letter, for a size of 1.
var capital = map[string]float64{menuFont: .837, titleFont: .688, bodyFont: .679, wornFont: .66, "Segoe UI": .70, "Bahnschrift": .70, "Cambria": .667}

var (
	iidDWrite5  = win.GUID{A: 0x958db99a, B: 0xbe2a, C: 0x4f09, D: [8]byte{0xaf, 0x7d, 0x65, 0x18, 0x98, 0x03, 0xd1, 0xd3}}
	iidBuilder1 = win.GUID{A: 0x3ff7715f, B: 0x3cdc, C: 0x4dc6, D: [8]byte{0x9b, 0x72, 0xec, 0x56, 0x21, 0xdc, 0xca, 0xfd}}
)

// loadFonts makes a collection with the fonts inside the program. It needs Windows 10 1703; without it the text uses the
// fonts of Windows.
func (c *canvas) loadFonts() error {
	const (
		registerLoader, collectionFromSet, newBuilder, newMemoryLoader = 13, 37, 43, 44

		loaderReference = 4
		builderSet      = 6
		builderAddFile  = 7
	)
	f, err := c.dw.Query(&iidDWrite5)
	if err != nil {
		return err
	}
	var loader, builder, set *win.Object
	if err = f.Try(newMemoryLoader, uintptr(unsafe.Pointer(&loader))); err != nil {
		return err
	}
	if err = f.Try(registerLoader, uintptr(unsafe.Pointer(loader))); err != nil {
		return err
	}
	if err = f.Try(newBuilder, uintptr(unsafe.Pointer(&builder))); err != nil {
		return err
	}
	defer builder.Release()
	b1, err := builder.Query(&iidBuilder1)
	if err != nil {
		return err
	}
	defer b1.Release()
	files, err := fontFiles.ReadDir("fonts")
	if err != nil {
		return err
	}
	for _, e := range files {
		data, err := fontFiles.ReadFile("fonts/" + e.Name())
		if err != nil {
			return err
		}
		if data, err = gz.Open(data); err != nil {
			return err
		}
		var file *win.Object
		// no owner: DirectWrite makes its own copy
		if err = loader.Try(loaderReference, uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(&data[0])), uintptr(uint32(len(data))), 0,
			uintptr(unsafe.Pointer(&file))); err != nil {
			return err
		}
		err = b1.Try(builderAddFile, uintptr(unsafe.Pointer(file)))
		file.Release()
		if err != nil {
			return err
		}
	}
	if err = b1.Try(builderSet, uintptr(unsafe.Pointer(&set))); err != nil {
		return err
	}
	defer set.Release()
	return f.Try(collectionFromSet, uintptr(unsafe.Pointer(set)), uintptr(unsafe.Pointer(&c.own)))
}

// has tells whether the family is inside the program.
func (c *canvas) has(family string) bool {
	const findFamily = 5
	var index, found uint32
	return c.own != nil && c.own.Try(findFamily, uintptr(unsafe.Pointer(utf16(family))), uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&found))) == nil && found != 0
}
