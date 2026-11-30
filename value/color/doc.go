// Package color holds the pure color math of color pickers and swatches:
// parsing CSS color text (ParseColor), converting between color spaces
// (ConvertColor), writing colors back out (FormatColor), fitting colors into
// a display's gamut (IsInGamut, ToGamut), mixing (MixColor) and comparing
// (ContrastRatio, ColorDistance).
//
// A Color is a space and three channels in that space's units, listed by
// Channels: sRGB, linear sRGB, Display P3 and XYZ channels run 0 to 1, HSL,
// HWB and HSV saturation, whiteness, blackness and value 0 to 100, Lab and
// LCH lightness 0 to 100, Oklab and Oklch lightness 0 to 1, and hues are
// degrees in [0, 360). A NaN channel or alpha is a missing ("none")
// component: conversions read it as 0, and MixColor takes the other color's
// value for it. A conversion into HSL, HWB, HSV, LCH or Oklch leaves the hue
// missing when the color has no hue, such as a gray.
//
// Every function is a plain function of its inputs, using only the standard
// library. Color implements the standard library's image/color.Color, and
// FromImageColor reads one.
package color
