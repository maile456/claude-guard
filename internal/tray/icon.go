package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

// makeCircleICO generates a minimal 32x32 PNG-in-ICO icon in memory (zero external assets).
func makeCircleICO(fill color.RGBA) []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	cx, cy := float64(size-1)/2.0, float64(size-1)/2.0
	rOuter := 13.5
	rInner := 11.0
	border := color.RGBA{R: 255, G: 255, B: 255, A: 235}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			dist2 := dx*dx + dy*dy
			if dist2 <= rInner*rInner {
				img.SetNRGBA(x, y, color.NRGBA(fill))
			} else if dist2 <= rOuter*rOuter {
				img.SetNRGBA(x, y, color.NRGBA(border))
			}
		}
	}

	var pngBuf bytes.Buffer
	_ = png.Encode(&pngBuf, img)
	pngBytes := pngBuf.Bytes()

	// Build ICO header (6 bytes) + ICONDIRENTRY (16 bytes) + PNG payload
	var ico bytes.Buffer
	// ICONDIR
	_ = binary.Write(&ico, binary.LittleEndian, uint16(0)) // reserved
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1)) // type = ICO
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1)) // count = 1
	// ICONDIRENTRY
	ico.WriteByte(byte(size))                                         // width
	ico.WriteByte(byte(size))                                         // height
	ico.WriteByte(0)                                                  // color count
	ico.WriteByte(0)                                                  // reserved
	_ = binary.Write(&ico, binary.LittleEndian, uint16(1))            // color planes
	_ = binary.Write(&ico, binary.LittleEndian, uint16(32))           // bit count
	_ = binary.Write(&ico, binary.LittleEndian, uint32(len(pngBytes))) // size in bytes
	_ = binary.Write(&ico, binary.LittleEndian, uint32(6+16))         // offset
	ico.Write(pngBytes)
	return ico.Bytes()
}

var (
	IconSafe   = makeCircleICO(color.RGBA{R: 34, G: 197, B: 94, A: 255})  // Green
	IconWarn   = makeCircleICO(color.RGBA{R: 245, G: 158, B: 11, A: 255}) // Amber
	IconDanger = makeCircleICO(color.RGBA{R: 239, G: 68, B: 68, A: 255})  // Red
	IconIdle   = makeCircleICO(color.RGBA{R: 148, G: 163, B: 184, A: 255}) // Slate
)
