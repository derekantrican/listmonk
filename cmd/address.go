package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/knadh/listmonk/models"
	"github.com/labstack/echo/v4"
)

// Subscribers' postal details live in their attributes (no schema change):
//
//	{"delivery": "mail", "address": {"company": "...", "address1": "...", "address2": "...",
//	 "city": "...", "state": "...", "zipcode": "...", "country": "US"}}
//
// "delivery" is absent (or "email") for subscribers who prefer email.
const (
	attribDelivery = "delivery"
	deliveryMail   = "mail"
	maxAddrField   = 200
)

// censusGeocoderURL is the US Census Bureau's free, keyless geocoder. It only knows US addresses
// (including Puerto Rico and the island areas) and matches against address ranges, so a match
// means "this street address exists", not a USPS deliverability check.
const censusGeocoderURL = "https://geocoding.geo.census.gov/geocoder/locations/address"

type addressCheckResp struct {
	Matched        bool              `json:"matched"`
	MatchedAddress string            `json:"matched_address"`
	Suggestion     map[string]string `json:"suggestion"`
}

// CheckAddress looks the given US address up in the Census geocoder and returns the
// standardized form of the best match, if any.
func (a *App) CheckAddress(c echo.Context) error {
	var req map[string]string
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, a.i18n.T("globals.messages.invalidData"))
	}

	country := strings.ToUpper(strings.TrimSpace(req["country"]))
	if country != "" && country != "US" && country != "PR" {
		return echo.NewHTTPError(http.StatusBadRequest, "The address checker only supports US addresses.")
	}
	street := strings.TrimSpace(req["address1"])
	if street == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Enter at least address line 1 to check.")
	}
	if strings.TrimSpace(req["zipcode"]) == "" && (strings.TrimSpace(req["city"]) == "" || strings.TrimSpace(req["state"]) == "") {
		return echo.NewHTTPError(http.StatusBadRequest, "Enter a ZIP code, or a city and state, to check.")
	}

	q := url.Values{}
	q.Set("street", street)
	q.Set("city", strings.TrimSpace(req["city"]))
	q.Set("state", strings.TrimSpace(req["state"]))
	q.Set("zip", strings.TrimSpace(req["zipcode"]))
	q.Set("benchmark", "Public_AR_Current")
	q.Set("format", "json")

	ctx, cancel := context.WithTimeout(c.Request().Context(), 15*time.Second)
	defer cancel()
	hreq, err := http.NewRequestWithContext(ctx, http.MethodGet, censusGeocoderURL+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(hreq)
	if err != nil {
		a.log.Printf("address check: error calling census geocoder: %v", err)
		return echo.NewHTTPError(http.StatusBadGateway, "The address checker couldn't be reached. Try again later.")
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || resp.StatusCode != http.StatusOK {
		a.log.Printf("address check: census geocoder returned HTTP %d: %v", resp.StatusCode, err)
		return echo.NewHTTPError(http.StatusBadGateway, "The address checker returned an error. Try again later.")
	}

	var out struct {
		Result struct {
			AddressMatches []struct {
				MatchedAddress string `json:"matchedAddress"`
			} `json:"addressMatches"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return echo.NewHTTPError(http.StatusBadGateway, fmt.Sprintf("Unexpected response from the address checker: %v", err))
	}

	if len(out.Result.AddressMatches) == 0 {
		return c.JSON(http.StatusOK, okResp{addressCheckResp{}})
	}

	// "4600 SILVER HILL RD, WASHINGTON, DC, 20233"
	m := out.Result.AddressMatches[0].MatchedAddress
	res := addressCheckResp{Matched: true, MatchedAddress: m}
	if p := strings.Split(m, ", "); len(p) == 4 {
		res.Suggestion = map[string]string{
			"address1": p[0],
			"city":     p[1],
			"state":    p[2],
			"zipcode":  p[3],
			"country":  "US",
		}
	}

	return c.JSON(http.StatusOK, okResp{res})
}

// postalForm is the delivery preference and address submitted from the public subscription
// form and the manage-preferences page.
type postalForm struct {
	PrefersMail bool
	Address     map[string]string
}

func readPostalForm(c echo.Context) (postalForm, error) {
	out := postalForm{
		PrefersMail: c.FormValue("prefers_mail") == "true",
		Address:     map[string]string{},
	}
	for _, k := range postalAddrFields {
		v := strings.TrimSpace(c.FormValue("addr_" + k))
		if len([]rune(v)) > maxAddrField {
			return out, echo.NewHTTPError(http.StatusBadRequest, "The address is too long.")
		}
		if v == "" {
			continue
		}
		if k == "country" {
			v = strings.ToUpper(v)
		}
		out.Address[k] = v
	}

	if out.PrefersMail {
		if miss := missingAddressFields("-", withDefaultCountry(out.Address)); len(miss) > 0 {
			return out, echo.NewHTTPError(http.StatusBadRequest,
				"To receive the newsletter by mail, please enter a complete address (missing "+strings.Join(miss, ", ")+").")
		}
	}

	return out, nil
}

// apply writes the preference and address into the subscriber's attributes. An unchecked
// preference keeps any address already on file, but switches delivery back to email.
func (p postalForm) apply(attribs models.JSON) models.JSON {
	if attribs == nil {
		attribs = models.JSON{}
	}
	if p.PrefersMail {
		attribs[attribDelivery] = deliveryMail
	} else {
		delete(attribs, attribDelivery)
	}
	if len(p.Address) > 0 {
		addr := make(map[string]any, len(p.Address))
		for k, v := range p.Address {
			addr[k] = v
		}
		attribs[attribAddress] = addr
	}
	return attribs
}

func withDefaultCountry(addr map[string]string) map[string]string {
	if addr["country"] != "" {
		return addr
	}
	out := make(map[string]string, len(addr)+1)
	for k, v := range addr {
		out[k] = v
	}
	out["country"] = "US"
	return out
}

// subscriberAddress returns a subscriber's address attributes as strings, for templates.
func subscriberAddress(s models.Subscriber) map[string]string {
	out := map[string]string{}
	if m, ok := s.Attribs[attribAddress].(map[string]any); ok {
		for _, k := range postalAddrFields {
			if v, ok := m[k]; ok && v != nil {
				out[k] = fmt.Sprint(v)
			}
		}
	}
	return out
}
