package utils

import (
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/meshery/meshkit/encoding"
	meshkiterrors "github.com/meshery/meshkit/errors"
)

// nilID is never a stored ID, and Meshery Server rejects it as a path ID.
const nilID = "00000000-0000-0000-0000-000000000000"

// LooksLikeID reports whether s is a full ID or the start of one: hex digits,
// with hyphens only where a UUID has them (8-4-4-4-12). Any other argument,
// such as a design name with letters past f, cannot match a stored ID, so it
// does not need the list of IDs to be resolved.
func LooksLikeID(s string) bool {
	if s == "" || len(s) > 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !isHexDigit(c) {
				return false
			}
		}
	}
	return true
}

// isFullID reports whether s has the shape of a complete ID.
func isFullID(s string) bool {
	return len(s) == 36 && LooksLikeID(s)
}

func isHexDigit(c byte) bool {
	return ('0' <= c && c <= '9') || ('a' <= c && c <= 'f') || ('A' <= c && c <= 'F')
}

// lookupConfigurationID confirms a full ID with one request to
// /api/{configuration}/{id}, instead of listing every configuration the user
// can see. found is false when the server reports no such configuration; any
// other failure is returned. When the response names the ID, that spelling is
// returned.
func lookupConfigurationID(mesheryServerUrl, configuration, id string) (string, bool, error) {
	req, err := NewRequest("GET", fmt.Sprintf("%s/api/%s/%s", mesheryServerUrl, configuration, url.PathEscape(id)), nil)
	if err != nil {
		return "", false, err
	}
	res, err := MakeRequest(req)
	if err != nil {
		if meshkiterrors.GetCode(err) == ErrNotFoundCode {
			return "", false, nil
		}
		return "", false, err
	}
	body, err := io.ReadAll(res.Body)
	SafeClose(res.Body)
	if err != nil {
		return "", false, ErrReadResponseBody(err)
	}
	var item struct {
		ID string `json:"id"`
	}
	if err := encoding.Unmarshal(body, &item); err == nil && strings.EqualFold(item.ID, id) {
		return item.ID, true, nil
	}
	return id, true, nil
}

// idCandidates returns the stored IDs that args can match. For designs, a full
// ID is confirmed with one request, an argument that cannot be the start of an
// ID needs no request, and only an ID prefix reads the list of IDs. Other
// configurations keep reading the list.
func idCandidates(mesheryServerUrl, args, configuration string) ([]string, error) {
	if configuration != "pattern" {
		return GetID(mesheryServerUrl, configuration)
	}
	if !LooksLikeID(args) {
		return nil, nil
	}
	if isFullID(args) {
		// A full ID can only match itself, so the list adds nothing.
		if args == nilID {
			return nil, nil
		}
		_, found, err := lookupConfigurationID(mesheryServerUrl, configuration, args)
		if err != nil || !found {
			return nil, err
		}
		// Keep the caller's spelling so the exact match below selects it.
		return []string{args}, nil
	}
	return GetID(mesheryServerUrl, configuration)
}
