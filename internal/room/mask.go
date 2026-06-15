package room

import (
	"image"
	"math"
	"os"
	"path/filepath"

	"gocv.io/x/gocv"
)

// RoiRadiusForImage returns crop radius for label-local flood fill on full-page blueprints.
func RoiRadiusForImage(imgH, imgW int, maxAreaRatio float64) int {
	maxArea := float64(imgH*imgW) * maxAreaRatio
	side := int(math.Sqrt(maxArea) * 0.95)
	return max(300, min(side/2, 900))
}

// ConstrainFillableToROI blocks flood fill outside the ROI by zeroing non-walkable exterior.
func ConstrainFillableToROI(fillable gocv.Mat, cx, cy, radius int) gocv.Mat {
	h, w := fillable.Rows(), fillable.Cols()
	out := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 0, 0), h, w, gocv.MatTypeCV8U)
	x1, x2 := max(0, cx-radius), min(w, cx+radius)
	y1, y2 := max(0, cy-radius), min(h, cy+radius)
	srcROI := fillable.Region(image.Rect(x1, y1, x2, y2))
	dstROI := out.Region(image.Rect(x1, y1, x2, y2))
	srcROI.CopyTo(&dstROI)
	return out
}

// ConstrainWallsToROI treats exterior as walls so re-flood cannot escape the ROI.
func ConstrainWallsToROI(walls gocv.Mat, cx, cy, radius int) gocv.Mat {
	h, w := walls.Rows(), walls.Cols()
	out := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(255, 255, 255, 0), h, w, gocv.MatTypeCV8U)
	x1, x2 := max(0, cx-radius), min(w, cx+radius)
	y1, y2 := max(0, cy-radius), min(h, cy+radius)
	srcROI := walls.Region(image.Rect(x1, y1, x2, y2))
	dstROI := out.Region(image.Rect(x1, y1, x2, y2))
	srcROI.CopyTo(&dstROI)
	return out
}

// BuildThreshWallMask returns white structural lines on black background.
func BuildThreshWallMask(gray gocv.Mat, threshold int) gocv.Mat {
	thresh := gocv.NewMat()
	gocv.Threshold(gray, &thresh, float32(threshold), 255, gocv.ThresholdBinaryInv)
	return thresh
}

// RemoveSmallWallLines removes small white line components while keeping structural walls.
func RemoveSmallWallLines(wallMask gocv.Mat, minArea int) gocv.Mat {
	labels := gocv.NewMat()
	stats := gocv.NewMat()
	centroids := gocv.NewMat()
	defer labels.Close()
	defer stats.Close()
	defer centroids.Close()

	nLabels := gocv.ConnectedComponentsWithStats(wallMask, &labels, &stats, &centroids)
	structural := gocv.NewMatWithSizeFromScalar(gocv.NewScalar(0, 0, 0, 0), wallMask.Rows(), wallMask.Cols(), gocv.MatTypeCV8U)

	for i := 1; i < nLabels; i++ {
		area := int(stats.GetIntAt(i, int(gocv.CC_STAT_AREA)))
		if area >= minArea {
			lower := labelScalar(i)
			upper := lower.Clone()
			component := gocv.NewMat()
			gocv.InRange(labels, lower, upper, &component)
			gocv.BitwiseOr(structural, component, &structural)
			component.Close()
			lower.Close()
			upper.Close()
		}
	}
	return structural
}

// BuildFillMaskFromThresh builds flood-fill and structural wall masks from thresholded lines.
func BuildFillMaskFromThresh(gray gocv.Mat, threshold, minWallArea int, outputDir string) (fillable, thresh, structural gocv.Mat) {
	thresh = BuildThreshWallMask(gray, threshold)
	structural = RemoveSmallWallLines(thresh, minWallArea)

	if err := os.MkdirAll(outputDir, 0o755); err == nil {
		gocv.IMWrite(filepath.Join(outputDir, "thresh.png"), thresh)
		gocv.IMWrite(filepath.Join(outputDir, "thresh_structural.png"), structural)
	}

	fillable = gocv.NewMat()
	gocv.BitwiseNot(structural, &fillable)
	return fillable, thresh, structural
}

// BuildWalkableMask returns the legacy white-background walkable mask.
func BuildWalkableMask(gray gocv.Mat, threshold int) gocv.Mat {
	mask := gocv.NewMat()
	gocv.Threshold(gray, &mask, float32(threshold), 255, gocv.ThresholdBinary)
	return mask
}

// FillInteriorGaps closes small holes inside the room caused by remaining fixture lines.
func FillInteriorGaps(roomMask gocv.Mat, kernelSize int) gocv.Mat {
	if kernelSize <= 0 {
		return roomMask.Clone()
	}
	kernel := gocv.GetStructuringElement(gocv.MorphEllipse, image.Pt(kernelSize, kernelSize))
	defer kernel.Close()
	closed := gocv.NewMat()
	gocv.MorphologyEx(roomMask, &closed, gocv.MorphClose, kernel)
	return closed
}
