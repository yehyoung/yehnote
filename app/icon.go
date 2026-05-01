package main

import (
	"bytes"
	"encoding/binary"
)

// makeYehnoteICO returns a 16x16 ICO with a stylized "Y" on a Yehnote-blue
// background. We synthesize the bytes at runtime so we don't have to bundle a
// binary asset alongside the source.
func makeYehnoteICO() []byte {
	pattern := []string{
		"................",
		"................",
		".XX..........XX.",
		"..XX........XX..",
		"...XX......XX...",
		"....XX....XX....",
		".....XX..XX.....",
		"......XXXX......",
		"......XXXX......",
		".......XX.......",
		".......XX.......",
		".......XX.......",
		".......XX.......",
		".......XX.......",
		"................",
		"................",
	}

	const w, h = 16, 16
	bmp := makeICOBitmap(pattern, w, h)

	var buf bytes.Buffer
	// ICONDIR (6 bytes)
	binary.Write(&buf, binary.LittleEndian, uint16(0))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	// ICONDIRENTRY (16 bytes)
	buf.WriteByte(byte(w))
	buf.WriteByte(byte(h))
	buf.WriteByte(0)
	buf.WriteByte(0)
	binary.Write(&buf, binary.LittleEndian, uint16(1))   // planes
	binary.Write(&buf, binary.LittleEndian, uint16(32))  // bpp
	binary.Write(&buf, binary.LittleEndian, uint32(len(bmp)))
	binary.Write(&buf, binary.LittleEndian, uint32(22)) // offset = 6+16
	buf.Write(bmp)
	return buf.Bytes()
}

func makeICOBitmap(pattern []string, w, h int) []byte {
	var buf bytes.Buffer

	// BITMAPINFOHEADER (40 bytes). Height is doubled for the AND mask.
	binary.Write(&buf, binary.LittleEndian, uint32(40))
	binary.Write(&buf, binary.LittleEndian, int32(w))
	binary.Write(&buf, binary.LittleEndian, int32(h*2))
	binary.Write(&buf, binary.LittleEndian, uint16(1))
	binary.Write(&buf, binary.LittleEndian, uint16(32))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, int32(0))
	binary.Write(&buf, binary.LittleEndian, int32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))
	binary.Write(&buf, binary.LittleEndian, uint32(0))

	// XOR mask: BGRA bottom-up.
	const blueB, blueG, blueR = byte(0xeb), byte(0x63), byte(0x25) // #2563eb
	for y := h - 1; y >= 0; y-- {
		row := pattern[y]
		for x := 0; x < w; x++ {
			if row[x] == 'X' {
				buf.WriteByte(0xff)
				buf.WriteByte(0xff)
				buf.WriteByte(0xff)
				buf.WriteByte(0xff)
			} else {
				buf.WriteByte(blueB)
				buf.WriteByte(blueG)
				buf.WriteByte(blueR)
				buf.WriteByte(0xff)
			}
		}
	}

	// AND mask: 1 bit per pixel, rows padded to 4-byte boundary.
	andRowBytes := ((w + 31) / 32) * 4
	for y := 0; y < h; y++ {
		for x := 0; x < andRowBytes; x++ {
			buf.WriteByte(0)
		}
	}
	return buf.Bytes()
}
