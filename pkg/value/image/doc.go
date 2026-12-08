// Package image holds the crop math and output of image croppers: a crop
// Region in image pixels with a quarter-turn rotation and flips, the moves a
// cropper makes on it (Fit, Clamp, WithAspect, Rotate, Flip), mapping points
// between the image and what the cropper shows (ToSource, FromSource), and
// CropImage, which writes the cropped image as PNG or JPEG.
//
// A region is a rectangle of the oriented image: the source rotated
// clockwise by Rotation degrees, then mirrored by FlipX and FlipY. That is
// the image a cropper shows, so a rectangle drawn over it is the region
// with no further math, and the output is what the rectangle covers.
//
// Every function is a plain function of its inputs, using only the standard
// library.
package image
