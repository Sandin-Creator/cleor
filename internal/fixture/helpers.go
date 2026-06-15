package fixture

import "image"

// contourCentroid returns the centroid of a contour polygon.
func contourCentroid(cnt []image.Point) (int, int, bool) {
	if len(cnt) < 3 {
		return 0, 0, false
	}
	var sumX, sumY float64
	for _, p := range cnt {
		sumX += float64(p.X)
		sumY += float64(p.Y)
	}
	n := float64(len(cnt))
	return int(sumX / n), int(sumY / n), true
}
