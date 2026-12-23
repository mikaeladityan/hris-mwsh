package attendance

import (
	"math"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

// haversineMeters is the great-circle distance between two points on the sphere of earthRadiusMeters.
func haversineMeters(lat1, lng1, lat2, lng2 float64) float64 {
	const toRad = math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLng := (lng2 - lng1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusMeters * math.Asin(math.Min(1, math.Sqrt(a)))
}

// ZoneJudgement is the result of the zone check of a WFO punch (BR11).
type ZoneJudgement struct {
	Result contract.AttendanceZoneResult
	// ZoneID is the zone that holds the point, or the nearest zone when the point is outside every zone.
	ZoneID string
	// DistanceM is the distance to the center of that zone, in whole meters. It is stored for the zone check only.
	DistanceM int
}

// judgeZones tests the point against the circles of a version. A point is IN_ZONE when its distance to the center of
// any zone is at most the radius (AC8: exactly the radius is inside). The distance is compared at millimeter precision.
// With several matching zones the nearest center wins. Outside every zone the nearest zone, by the distance beyond its
// edge, is named. An empty list is OUT_OF_ZONE: the caller answers BR12 before it asks.
func judgeZones(zones []Zone, lat, lng float64) ZoneJudgement {
	best := ZoneJudgement{Result: contract.AttendanceZoneResultOUTOFZONE}
	if len(zones) == 0 {
		return best
	}
	inside := false
	bestScore := math.Inf(1)
	for _, z := range zones {
		d := haversineMeters(z.Latitude, z.Longitude, lat, lng)
		contained := math.Round(d*distanceStepsPerMeter)/distanceStepsPerMeter <= float64(z.RadiusM)
		var score float64
		switch {
		case contained && !inside:
			inside, bestScore = true, math.Inf(1) // the first containing zone replaces every outside candidate
			score = d
		case contained:
			score = d
		case inside:
			continue
		default:
			score = d - float64(z.RadiusM) // the distance beyond the edge
		}
		if score < bestScore {
			bestScore = score
			best.ZoneID = z.ID
			best.DistanceM = int(math.Round(d))
		}
	}
	if inside {
		best.Result = contract.AttendanceZoneResultINZONE
	}
	return best
}

// zoneFlags is the one flag that the zone result gives: OUT_OF_ZONE (BR40).
func zoneFlags(result contract.AttendanceZoneResult) []contract.AttendanceFlag {
	if result == contract.AttendanceZoneResultOUTOFZONE {
		return []contract.AttendanceFlag{contract.AttendanceFlagOUTOFZONE}
	}
	return nil
}
