package geo

import (
	"fmt"
	"math"
)

const earthRadiusM = 6371000.0

// Pt is a geographic point.
type Pt struct {
	Lon float64
	Lat float64
}

func FromPair(pair [2]float64) Pt {
	return Pt{Lon: pair[0], Lat: pair[1]}
}

// HaversineMeters returns the distance between two points.
func HaversineMeters(a, b Pt) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLat := lat2 - lat1
	dLon := (b.Lon - a.Lon) * math.Pi / 180
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * earthRadiusM * math.Asin(math.Sqrt(h))
}

// project converts a point to local meters using an equirectangular projection
// around lat0. Good enough for a city-scale demo.
func project(p Pt, lat0 float64) (x, y float64) {
	x = p.Lon * math.Pi / 180 * earthRadiusM * math.Cos(lat0*math.Pi/180)
	y = p.Lat * math.Pi / 180 * earthRadiusM
	return x, y
}

// DistancePointToSegmentMeters returns the distance from p to segment a-b.
func DistancePointToSegmentMeters(p, a, b Pt) float64 {
	lat0 := (p.Lat + a.Lat + b.Lat) / 3
	px, py := project(p, lat0)
	ax, ay := project(a, lat0)
	bx, by := project(b, lat0)

	dx := bx - ax
	dy := by - ay
	if dx == 0 && dy == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	cx := ax + t*dx
	cy := ay + t*dy
	return math.Hypot(px-cx, py-cy)
}

// DistanceToRouteMeters returns the minimum distance and the segment index.
func DistanceToRouteMeters(route []Pt, p Pt) (float64, int) {
	if len(route) == 0 {
		return math.Inf(1), -1
	}
	if len(route) == 1 {
		return HaversineMeters(route[0], p), 0
	}
	best := math.Inf(1)
	bestIndex := 0
	for i := 0; i < len(route)-1; i++ {
		distance := DistancePointToSegmentMeters(p, route[i], route[i+1])
		if distance < best {
			best = distance
			bestIndex = i
		}
	}
	return best, bestIndex
}

// CumulativeLengths returns the cumulative distance at each vertex.
func CumulativeLengths(route []Pt) []float64 {
	if len(route) == 0 {
		return nil
	}
	result := make([]float64, len(route))
	for i := 1; i < len(route); i++ {
		result[i] = result[i-1] + HaversineMeters(route[i-1], route[i])
	}
	return result
}

// RouteLengthMeters returns the total length of a route.
func RouteLengthMeters(route []Pt) float64 {
	lengths := CumulativeLengths(route)
	if len(lengths) == 0 {
		return 0
	}
	return lengths[len(lengths)-1]
}

// PointAtDistance interpolates a point at a given distance along the route and
// returns the course in degrees.
func PointAtDistance(route []Pt, distance float64) (Pt, float64, error) {
	if len(route) < 2 {
		return Pt{}, 0, fmt.Errorf("route must have at least 2 points")
	}
	lengths := CumulativeLengths(route)
	total := lengths[len(lengths)-1]
	if distance < 0 {
		distance = 0
	}
	if distance > total {
		distance = total
	}
	index := 0
	for index < len(lengths)-1 && lengths[index+1] < distance {
		index++
	}
	next := index + 1
	if next >= len(route) {
		next = len(route) - 1
	}
	segmentLength := lengths[next] - lengths[index]
	ratio := 0.0
	if segmentLength > 0 {
		ratio = (distance - lengths[index]) / segmentLength
	}
	a := route[index]
	b := route[next]
	point := Pt{
		Lon: a.Lon + (b.Lon-a.Lon)*ratio,
		Lat: a.Lat + (b.Lat-a.Lat)*ratio,
	}
	return point, bearingDegrees(a, b), nil
}

// OffsetPoint moves a point by distance meters along a bearing.
func OffsetPoint(p Pt, bearingDeg, distanceM float64) Pt {
	bearing := bearingDeg * math.Pi / 180
	dLat := distanceM * math.Cos(bearing) / 111320.0
	dLon := distanceM * math.Sin(bearing) / (111320.0 * math.Cos(p.Lat*math.Pi/180))
	return Pt{Lon: p.Lon + dLon, Lat: p.Lat + dLat}
}

func bearingDegrees(a, b Pt) float64 {
	lat1 := a.Lat * math.Pi / 180
	lat2 := b.Lat * math.Pi / 180
	dLon := (b.Lon - a.Lon) * math.Pi / 180
	y := math.Sin(dLon) * math.Cos(lat2)
	x := math.Cos(lat1)*math.Sin(lat2) - math.Sin(lat1)*math.Cos(lat2)*math.Cos(dLon)
	return math.Atan2(y, x) * 180 / math.Pi
}

// BBox returns the bounding box of a route.
func BBox(route []Pt) (minLon, minLat, maxLon, maxLat float64) {
	if len(route) == 0 {
		return 0, 0, 0, 0
	}
	minLon, maxLon = route[0].Lon, route[0].Lon
	minLat, maxLat = route[0].Lat, route[0].Lat
	for _, point := range route[1:] {
		if point.Lon < minLon {
			minLon = point.Lon
		}
		if point.Lon > maxLon {
			maxLon = point.Lon
		}
		if point.Lat < minLat {
			minLat = point.Lat
		}
		if point.Lat > maxLat {
			maxLat = point.Lat
		}
	}
	return minLon, minLat, maxLon, maxLat
}
