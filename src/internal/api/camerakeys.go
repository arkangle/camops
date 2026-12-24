package api

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
)

// A broadcast camera's select key: one printable character (kept in lower
// case) or a function key F1-F12. The broadcast page already uses some keys;
// web/src/lib/cameraKeys.ts keeps the same list.
var reservedCameraKeys = map[string]string{
	"-": "zoom", "=": "zoom", "+": "zoom", "_": "zoom",
	"f": "focus", "e": "exposure mode", "w": "white balance", "c": "the switcher's Cut", "a": "the switcher's Auto",
	"p": "the switcher's Preview", "v": "Show/Hide Controls",
}

var functionKey = regexp.MustCompile(`^[Ff]([1-9]|1[0-2])$`)

// normalizeCameraKey returns the stored form of a key: F1-F12 in upper case,
// a character in lower case. ok is false for anything else.
func normalizeCameraKey(k string) (key string, ok bool) {
	if functionKey.MatchString(k) {
		return strings.ToUpper(k), true
	}
	r, n := utf8.DecodeRuneInString(k)
	if n == 0 || n != len(k) || r == utf8.RuneError || !unicode.IsGraphic(r) || unicode.IsSpace(r) {
		return "", false
	}
	return strings.ToLower(k), true
}

// checkCameraKeys validates a broadcast's camera keys (slug -> key) against
// its cameras and returns them normalized; empty keys are dropped.
func checkCameraKeys(slugs []string, keys map[string]string) (map[string]string, error) {
	in := map[string]bool{}
	for _, s := range slugs {
		in[s] = true
	}
	out := map[string]string{}
	usedBy := map[string]string{}
	// Go over cameras in order so errors name the same camera each time.
	for _, slug := range slugs {
		raw := keys[slug]
		if raw == "" {
			continue
		}
		k, ok := normalizeCameraKey(raw)
		if !ok {
			return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("camera %s: key %q must be one character or F1-F12", slug, raw))
		}
		if why, bad := reservedCameraKeys[k]; bad {
			return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("camera %s: key %s is used for %s", slug, k, why))
		}
		if other, dup := usedBy[k]; dup {
			return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("camera %s: key %s is used by camera %s", slug, k, other))
		}
		usedBy[k] = slug
		out[slug] = k
	}
	for slug, k := range keys {
		if !in[slug] && k != "" {
			return nil, huma.Error422UnprocessableEntity("camera_keys: camera " + slug + " is not in this broadcast")
		}
	}
	return out, nil
}
