package devicesession

import "strings"

// UnknownLabel is the label of a device whose user agent names no known browser or system.
const UnknownLabel = "Perangkat tidak dikenal"

// Label makes the device label of a session from the user agent, once at sign-in (data.md → Device sessions): for
// example "Chrome di Android" or "Safari di iPhone". It returns only a fixed phrase built from this list. No text of
// the user agent enters the label, so a forged agent cannot put text on the screen of another device. The label is at
// most 80 characters by construction.
func Label(userAgent string) string {
	ua := strings.ToLower(userAgent)
	browser, system := browserOf(ua), systemOf(ua)
	switch {
	case browser != "" && system != "":
		return browser + " di " + system
	case browser != "":
		return browser
	case system != "":
		return system
	}
	return UnknownLabel
}

// browserOf checks the specific tokens first: Edge, Opera, and Samsung Internet also carry "chrome"; Chrome on iOS
// says "crios"; every Chromium and iOS browser also says "safari".
func browserOf(ua string) string {
	switch {
	case strings.Contains(ua, "edg/"), strings.Contains(ua, "edga/"), strings.Contains(ua, "edgios/"):
		return "Edge"
	case strings.Contains(ua, "opr/"), strings.Contains(ua, "opera"):
		return "Opera"
	case strings.Contains(ua, "samsungbrowser"):
		return "Samsung Internet"
	case strings.Contains(ua, "firefox/"), strings.Contains(ua, "fxios/"):
		return "Firefox"
	case strings.Contains(ua, "chrome/"), strings.Contains(ua, "crios/"):
		return "Chrome"
	case strings.Contains(ua, "safari/"):
		return "Safari"
	}
	return ""
}

// systemOf checks Android before Linux (an Android agent says both) and iPhone or iPad before Mac (an iPad agent may
// say "Macintosh").
func systemOf(ua string) string {
	switch {
	case strings.Contains(ua, "android"):
		return "Android"
	case strings.Contains(ua, "iphone"):
		return "iPhone"
	case strings.Contains(ua, "ipad"):
		return "iPad"
	case strings.Contains(ua, "windows"):
		return "Windows"
	case strings.Contains(ua, "macintosh"), strings.Contains(ua, "mac os x"):
		return "Mac"
	case strings.Contains(ua, "cros"):
		return "Chromebook"
	case strings.Contains(ua, "linux"):
		return "Linux"
	}
	return ""
}
