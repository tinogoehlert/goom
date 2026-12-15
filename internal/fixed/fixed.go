// Package fixed implements 16.16 fixed point numbers and binary angles.
package fixed

import "math"

type Fixed int32

const (
	FracBits       = 16
	One      Fixed = 1 << FracBits
	Max      Fixed = math.MaxInt32
	Min      Fixed = math.MinInt32
)

func Int(i int) Fixed { return Fixed(i << FracBits) }

func Float(f float64) Fixed { return Fixed(f * float64(One)) }

// Int floors.
func (f Fixed) Int() int { return int(f >> FracBits) }

func (f Fixed) Float() float64 { return float64(f) / float64(One) }

func Mul(a, b Fixed) Fixed { return Fixed((int64(a) * int64(b)) >> FracBits) }

// Div saturates on overflow.
func Div(a, b Fixed) Fixed {
	if (abs(a) >> 14) >= abs(b) {
		if (a ^ b) < 0 {
			return Min
		}
		return Max
	}
	return Fixed((int64(a) << FracBits) / int64(b))
}

func Abs(a Fixed) Fixed { return abs(a) }

func abs(a Fixed) Fixed {
	if a < 0 {
		return -a
	}
	return a
}

func ApproxDistance(dx, dy Fixed) Fixed {
	dx, dy = abs(dx), abs(dy)
	if dx < dy {
		return dx + dy - dx>>1
	}
	return dx + dy - dy>>1
}

// Angle maps the full circle onto uint32.
type Angle uint32

const (
	Ang45  Angle = 0x20000000
	Ang90  Angle = 0x40000000
	Ang180 Angle = 0x80000000
	Ang270 Angle = 0xc0000000
	AngMax Angle = 0xffffffff
	Ang1   Angle = Ang45 / 45
)

const (
	FineAngles     = 8192
	FineMask       = FineAngles - 1
	AngleToFine    = 19 // shift
	SlopeRange     = 2048
	slopeBits      = 11
	DBits          = FracBits - slopeBits
	fineSineLength = FineAngles * 5 / 4
)

var (
	FineSine    [fineSineLength]Fixed
	FineCosine  []Fixed
	FineTangent [FineAngles / 2]Fixed
	TanToAngle  [SlopeRange + 1]Angle
)

func init() {
	for i := range FineSine {
		a := (float64(i) + 0.5) * 2 * math.Pi / FineAngles
		FineSine[i] = Fixed(math.Sin(a) * float64(One))
	}
	FineCosine = FineSine[FineAngles/4:]
	for i := range FineTangent {
		a := (float64(i) - FineAngles/4 + 0.5) * math.Pi / (FineAngles / 2)
		t := math.Tan(a) * float64(One)
		if t > float64(Max) {
			t = float64(Max)
		} else if t < float64(Min) {
			t = float64(Min)
		}
		FineTangent[i] = Fixed(t)
	}
	for i := range TanToAngle {
		a := math.Atan(float64(i)/SlopeRange) / (2 * math.Pi) * 4294967296.0
		TanToAngle[i] = Angle(uint32(a))
	}
}

func (a Angle) Fine() int { return int(a >> AngleToFine) }

func Sin(a Angle) Fixed { return FineSine[a>>AngleToFine] }

func Cos(a Angle) Fixed { return FineCosine[a>>AngleToFine] }

func (a Angle) Degrees() float64 { return float64(a) / 4294967296.0 * 360 }

func FromDegrees(d float64) Angle {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return Angle(uint32(d / 360 * 4294967296.0))
}

func slopeDiv(num, den uint32) int {
	if den < 512 {
		return SlopeRange
	}
	ans := (num << 3) / (den >> 8)
	if ans > SlopeRange {
		return SlopeRange
	}
	return int(ans)
}

func PointToAngle(x, y Fixed) Angle {
	if x == 0 && y == 0 {
		return 0
	}
	if x >= 0 {
		if y >= 0 {
			if x > y {
				return TanToAngle[slopeDiv(uint32(y), uint32(x))] // octant 0
			}
			return Ang90 - 1 - TanToAngle[slopeDiv(uint32(x), uint32(y))] // octant 1
		}
		y = -y
		if x > y {
			return -TanToAngle[slopeDiv(uint32(y), uint32(x))] // octant 8
		}
		return Ang270 + TanToAngle[slopeDiv(uint32(x), uint32(y))] // octant 7
	}
	x = -x
	if y >= 0 {
		if x > y {
			return Ang180 - 1 - TanToAngle[slopeDiv(uint32(y), uint32(x))] // octant 3
		}
		return Ang90 + TanToAngle[slopeDiv(uint32(x), uint32(y))] // octant 2
	}
	y = -y
	if x > y {
		return Ang180 + TanToAngle[slopeDiv(uint32(y), uint32(x))] // octant 4
	}
	return Ang270 - 1 - TanToAngle[slopeDiv(uint32(x), uint32(y))] // octant 5
}

func PointToAngle2(x1, y1, x2, y2 Fixed) Angle { return PointToAngle(x2-x1, y2-y1) }
