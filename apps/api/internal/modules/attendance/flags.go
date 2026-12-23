package attendance

import "time"

// staleLocation reports the flag STALE_LOCATION (BR36, AC48): the position time is older than the challenge, or it is
// more than positionSkew ahead of the server time. A position at the challenge time, or exactly positionSkew ahead, is
// not stale. The position time comes from the device; only this check uses it, and the stored time is the server time.
func staleLocation(challengeIssuedAt, positionAt, serverNow time.Time) bool {
	return positionAt.Before(challengeIssuedAt) || positionAt.After(serverNow.Add(positionSkew))
}

// travelPoint is a stored point of a punch with its server time, for the speed check.
type travelPoint struct {
	Lat, Lng float64
	At       time.Time
}

// implausibleTravel reports the flag IMPLAUSIBLE_TRAVEL (BR32, AC43): the speed between two punches is above
// maxSpeedKmh. A speed of exactly the limit is plausible. Two different places at the same instant are implausible.
func implausibleTravel(previous, current travelPoint) bool {
	meters := haversineMeters(previous.Lat, previous.Lng, current.Lat, current.Lng)
	seconds := current.At.Sub(previous.At).Seconds()
	if seconds <= 0 {
		return meters > 0
	}
	return meters/seconds*3.6 > maxSpeedKmh // m/s to km/h
}
