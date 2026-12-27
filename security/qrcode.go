package security

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// ErrQRContentTooLong indicates the input exceeds the supported QR code capacity.
var ErrQRContentTooLong = errors.New("filago/security: QR content exceeds maximum capacity")

// qrVersionSpec defines ISO/IEC 18004 QR Version parameters for Error Correction Level L.
// Byte mode capacity covers typical otpauth://totp/ URIs (up to 367 bytes at version 12).
type qrVersionSpec struct {
	version    int
	totalCode  int // total codewords (data + ecc)
	ecPerBlock int
	blocksG1   int
	dataG1     int
	blocksG2   int
	dataG2     int
	alignPos   []int
}

// dataCodewords returns the number of codewords for the mode, the length, and the data.
func (s qrVersionSpec) dataCodewords() int { return s.blocksG1*s.dataG1 + s.blocksG2*s.dataG2 }

// lengthBits returns the size of the field with the number of bytes.
func (s qrVersionSpec) lengthBits() int {
	if s.version >= 10 {
		return 16
	}
	return 8
}

var qrVersionsL = []qrVersionSpec{
	{1, 26, 7, 1, 19, 0, 0, nil},
	{2, 44, 10, 1, 34, 0, 0, []int{6, 18}},
	{3, 70, 15, 1, 55, 0, 0, []int{6, 22}},
	{4, 100, 20, 1, 80, 0, 0, []int{6, 26}},
	{5, 134, 26, 1, 108, 0, 0, []int{6, 30}},
	{6, 172, 18, 2, 68, 0, 0, []int{6, 34}},
	{7, 196, 20, 2, 78, 0, 0, []int{6, 22, 38}},
	{8, 242, 24, 2, 97, 0, 0, []int{6, 24, 42}},
	{9, 292, 30, 2, 116, 0, 0, []int{6, 26, 46}},
	{10, 346, 18, 2, 68, 2, 69, []int{6, 28, 50}},
	{11, 404, 20, 4, 81, 0, 0, []int{6, 30, 54}},
	{12, 466, 24, 2, 92, 2, 93, []int{6, 32, 58}},
}

// GenerateQRCodeMatrix encodes data as an ISO/IEC 18004 QR Code (Byte mode, ECC Level L)
// and returns the boolean dark-module matrix (size x size).
func GenerateQRCodeMatrix(data string) ([][]bool, error) {
	raw := []byte(data)
	fits := slices.IndexFunc(qrVersionsL, func(s qrVersionSpec) bool {
		return 4+s.lengthBits()+len(raw)*8 <= s.dataCodewords()*8
	})
	if fits < 0 {
		return nil, ErrQRContentTooLong
	}
	spec := qrVersionsL[fits]

	codewords := encodeQRCodewords(raw, spec)
	size := spec.version*4 + 17
	modules := make([][]bool, size)
	isFunc := make([][]bool, size)
	for y := range size {
		modules[y] = make([]bool, size)
		isFunc[y] = make([]bool, size)
	}

	drawFunctionPatterns(modules, isFunc, spec)
	placeDataBits(modules, isFunc, codewords)

	if spec.version >= 7 {
		drawVersionBits(modules, spec.version)
	}

	// Each mask gives a valid code. The one with the lowest penalty is the easiest to scan.
	var best [][]bool
	bestPenalty := math.MaxInt
	for mask := range 8 {
		candidate := cloneMatrix(modules)
		applyQRMask(candidate, isFunc, mask)
		drawFormatBits(candidate, mask)
		if penalty := qrPenaltyScore(candidate); penalty < bestPenalty {
			best, bestPenalty = candidate, penalty
		}
	}
	return best, nil
}

// GenerateQRCodeSVG renders data as a compact, self-contained SVG QR code suitable
// for inline display in authenticator setup flows (with a 4-module quiet zone).
func GenerateQRCodeSVG(data string) (string, error) {
	matrix, err := GenerateQRCodeMatrix(data)
	if err != nil {
		return "", err
	}
	const quiet = 4
	n := len(matrix)
	dim := n + quiet*2

	var path strings.Builder
	for y := range n {
		for x := range n {
			if matrix[y][x] {
				fmt.Fprintf(&path, "M%d,%dh1v1h-1z", x+quiet, y+quiet)
			}
		}
	}

	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="200" height="200" role="img" aria-label="TOTP QR Code" shape-rendering="crispEdges"><rect width="100%%" height="100%%" fill="#ffffff"/><path d="%s" fill="#09090b"/></svg>`,
		dim, dim, path.String(),
	), nil
}

func encodeQRCodewords(raw []byte, spec qrVersionSpec) []byte {
	totalData := spec.dataCodewords()
	var bits []byte
	appendBits := func(val, length int) {
		for i := length - 1; i >= 0; i-- {
			bits = append(bits, byte((val>>i)&1))
		}
	}
	// Byte mode indicator (0100).
	appendBits(0x4, 4)
	appendBits(len(raw), spec.lengthBits())
	for _, b := range raw {
		appendBits(int(b), 8)
	}
	// Terminator (up to 4 zero bits).
	appendBits(0, min(4, totalData*8-len(bits)))
	// Byte-align.
	for len(bits)%8 != 0 {
		bits = append(bits, 0)
	}

	dataBytes := make([]byte, 0, totalData)
	for i := 0; i < len(bits); i += 8 {
		var b byte
		for j := range 8 {
			b = (b << 1) | bits[i+j]
		}
		dataBytes = append(dataBytes, b)
	}
	padBytes := [2]byte{0xEC, 0x11}
	for i := 0; len(dataBytes) < totalData; i++ {
		dataBytes = append(dataBytes, padBytes[i&1])
	}

	// Split into blocks and compute Reed-Solomon ECC per block.
	gen := rsGeneratorPoly(spec.ecPerBlock)
	numBlocks := spec.blocksG1 + spec.blocksG2
	dataBlocks := make([][]byte, numBlocks)
	eccBlocks := make([][]byte, numBlocks)
	rest := dataBytes
	for i := range numBlocks {
		size := spec.dataG1
		if i >= spec.blocksG1 {
			size = spec.dataG2
		}
		dataBlocks[i], rest = rest[:size], rest[size:]
		eccBlocks[i] = rsRemainder(dataBlocks[i], gen)
	}

	// The code has the first byte of each block, then the second byte of each block, and so on.
	out := make([]byte, 0, spec.totalCode)
	for i := range max(spec.dataG1, spec.dataG2) {
		for _, block := range dataBlocks {
			if i < len(block) {
				out = append(out, block[i])
			}
		}
	}
	for i := range spec.ecPerBlock {
		for _, ecc := range eccBlocks {
			out = append(out, ecc[i])
		}
	}
	return out
}

func gfMul(x, y byte) byte {
	var z byte
	for i := 7; i >= 0; i-- {
		hi := z & 0x80
		z <<= 1
		if hi != 0 {
			z ^= 0x1D // GF(2^8) primitive polynomial x^8 + x^4 + x^3 + x^2 + 1 (0x11D)
		}
		if (y>>i)&1 != 0 {
			z ^= x
		}
	}
	return z
}

func rsGeneratorPoly(degree int) []byte {
	poly := make([]byte, degree)
	poly[degree-1] = 1
	root := byte(1)
	for range degree {
		for j := range degree {
			poly[j] = gfMul(poly[j], root)
			if j+1 < degree {
				poly[j] ^= poly[j+1]
			}
		}
		root = gfMul(root, 0x02)
	}
	return poly
}

func rsRemainder(data, gen []byte) []byte {
	rem := make([]byte, len(gen))
	for _, b := range data {
		factor := b ^ rem[0]
		copy(rem, rem[1:])
		rem[len(rem)-1] = 0
		for i, g := range gen {
			rem[i] ^= gfMul(g, factor)
		}
	}
	return rem
}

func drawFunctionPatterns(modules, isFunc [][]bool, spec qrVersionSpec) {
	size := len(modules)
	setFunc := func(x, y int, dark bool) {
		if x >= 0 && y >= 0 && x < size && y < size {
			modules[y][x] = dark
			isFunc[y][x] = true
		}
	}

	// Finder patterns + separators.
	drawFinder := func(cx, cy int) {
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				dist := max(dx, -dx, dy, -dy)
				setFunc(cx+dx, cy+dy, dist != 2 && dist != 4)
			}
		}
	}
	drawFinder(3, 3)
	drawFinder(size-4, 3)
	drawFinder(3, size-4)

	// Alignment patterns.
	pos := spec.alignPos
	for i, cy := range pos {
		for j, cx := range pos {
			if (i == 0 && j == 0) || (i == 0 && j == len(pos)-1) || (i == len(pos)-1 && j == 0) {
				continue
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					setFunc(cx+dx, cy+dy, max(dx, -dx, dy, -dy) != 1)
				}
			}
		}
	}

	// Reserve format info areas and dark module.
	for i := 0; i <= 8; i++ {
		setFunc(8, i, false)
		setFunc(i, 8, false)
	}
	for i := size - 8; i < size; i++ {
		setFunc(8, i, false)
		setFunc(i, 8, false)
	}
	setFunc(8, size-8, true)

	// Timing patterns. They come after the format areas, which cross them.
	for i := 8; i < size-8; i++ {
		setFunc(6, i, i%2 == 0)
		setFunc(i, 6, i%2 == 0)
	}

	// Reserve version info areas for version >= 7.
	if spec.version >= 7 {
		for i := range 6 {
			for j := range 3 {
				setFunc(size-11+j, i, false)
				setFunc(i, size-11+j, false)
			}
		}
	}
}

func placeDataBits(modules, isFunc [][]bool, codewords []byte) {
	size := len(modules)
	bitIdx := 0
	totalBits := len(codewords) * 8
	for right := size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		for vert := range size {
			for j := range 2 {
				x := right - j
				upward := ((right + 1) & 2) == 0
				y := vert
				if upward {
					y = size - 1 - vert
				}
				if !isFunc[y][x] {
					dark := false
					if bitIdx < totalBits {
						dark = ((codewords[bitIdx>>3] >> uint(7-(bitIdx&7))) & 1) != 0
						bitIdx++
					}
					modules[y][x] = dark
				}
			}
		}
	}
}

func applyQRMask(modules, isFunc [][]bool, mask int) {
	size := len(modules)
	for y := range size {
		for x := range size {
			if isFunc[y][x] {
				continue
			}
			var invert bool
			switch mask {
			case 0:
				invert = (x+y)%2 == 0
			case 1:
				invert = y%2 == 0
			case 2:
				invert = x%3 == 0
			case 3:
				invert = (x+y)%3 == 0
			case 4:
				invert = (y/2+x/3)%2 == 0
			case 5:
				invert = (x*y)%2+(x*y)%3 == 0
			case 6:
				invert = ((x*y)%2+(x*y)%3)%2 == 0
			case 7:
				invert = ((x+y)%2+(x*y)%3)%2 == 0
			}
			if invert {
				modules[y][x] = !modules[y][x]
			}
		}
	}
}

func drawFormatBits(modules [][]bool, mask int) {
	size := len(modules)
	// ECC Level L format indicator = 01 (binary) -> value 1.
	data := (1 << 3) | mask
	rem := data
	for range 10 {
		rem = (rem << 1) ^ ((rem >> 9) * 0x537)
	}
	bits := ((data << 10) | rem) ^ 0x5412

	for i := 0; i <= 5; i++ {
		modules[i][8] = ((bits >> i) & 1) != 0
	}
	modules[7][8] = ((bits >> 6) & 1) != 0
	modules[8][8] = ((bits >> 7) & 1) != 0
	modules[8][7] = ((bits >> 8) & 1) != 0
	for i := 9; i < 15; i++ {
		modules[8][14-i] = ((bits >> i) & 1) != 0
	}
	for i := range 8 {
		modules[8][size-1-i] = ((bits >> i) & 1) != 0
	}
	for i := 8; i < 15; i++ {
		modules[size-15+i][8] = ((bits >> i) & 1) != 0
	}
	modules[size-8][8] = true
}

func drawVersionBits(modules [][]bool, version int) {
	size := len(modules)
	rem := version
	for range 12 {
		rem = (rem << 1) ^ ((rem >> 11) * 0x1F25)
	}
	bits := (version << 12) | rem
	for i := range 18 {
		bit := ((bits >> i) & 1) != 0
		a := size - 11 + (i % 3)
		b := i / 3
		modules[b][a] = bit
		modules[a][b] = bit
	}
}

func qrPenaltyScore(modules [][]bool) int {
	size := len(modules)
	penalty := 0
	// Runs of five or more modules with the same colour, in rows and in columns.
	runs := func(at func(line, i int) bool) {
		for line := range size {
			length := 1
			for i := 1; i < size; i++ {
				if at(line, i) != at(line, i-1) {
					length = 1
					continue
				}
				length++
				if length == 5 {
					penalty += 3
				} else if length > 5 {
					penalty++
				}
			}
		}
	}
	runs(func(y, x int) bool { return modules[y][x] })
	runs(func(x, y int) bool { return modules[y][x] })

	// 2x2 blocks of same color.
	for y := range size - 1 {
		for x := range size - 1 {
			c := modules[y][x]
			if c == modules[y][x+1] && c == modules[y+1][x] && c == modules[y+1][x+1] {
				penalty += 3
			}
		}
	}
	return penalty
}

func cloneMatrix(src [][]bool) [][]bool {
	out := make([][]bool, len(src))
	for i := range src {
		out[i] = slices.Clone(src[i])
	}
	return out
}
