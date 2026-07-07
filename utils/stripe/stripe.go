// Package stripe wraps the handful of Stripe REST calls the app needs to start a
// subscription (hosted Checkout) and manage/cancel one (hosted Billing Portal).
// It talks to the Stripe API directly over HTTP with a secret key, matching the
// pattern already used by utils/subscriber_sync.
package stripe

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const apiBase = "https://api.stripe.com/v1"

func do(req *http.Request, apiKey string) ([]byte, error) {
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := http.DefaultClient.Do(req)

	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)

	if err != nil {
		return nil, err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("stripe %s returned %d: %s", req.URL.Path, resp.StatusCode, string(body))
	}

	return body, nil
}

func get(apiKey, path string) ([]byte, error) {
	req, err := http.NewRequest("GET", apiBase+path, nil)

	if err != nil {
		return nil, err
	}

	return do(req, apiKey)
}

func post(apiKey, path string, form url.Values) ([]byte, error) {
	req, err := http.NewRequest("POST", apiBase+path, strings.NewReader(form.Encode()))

	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	return do(req, apiKey)
}

// GetActivePriceForProduct returns the id of an active price for a Stripe product
// (subscription tiers are stored as product ids, but Checkout needs a price id).
func GetActivePriceForProduct(apiKey, productId string) (string, error) {
	body, err := get(apiKey, "/prices?active=true&limit=1&product="+url.QueryEscape(productId))

	if err != nil {
		return "", err
	}

	var resp struct {
		Data []struct {
			Id string `json:"id"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return "", err
	}

	if len(resp.Data) == 0 {
		return "", fmt.Errorf("no active price found for product %s", productId)
	}

	return resp.Data[0].Id, nil
}

// CreateSubscriptionCheckout creates a hosted Checkout Session for a subscription
// price and returns the URL to redirect the customer to.
func CreateSubscriptionCheckout(apiKey, priceId, customerEmail, successURL, cancelURL string) (string, error) {
	form := url.Values{}
	form.Set("mode", "subscription")
	form.Set("line_items[0][price]", priceId)
	form.Set("line_items[0][quantity]", "1")
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)

	if customerEmail != "" {
		form.Set("customer_email", customerEmail)
	}

	body, err := post(apiKey, "/checkout/sessions", form)

	if err != nil {
		return "", err
	}

	var resp struct {
		URL string `json:"url"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return "", err
	}

	if resp.URL == "" {
		return "", errors.New("stripe did not return a checkout url")
	}

	return resp.URL, nil
}

// GetCustomerIdByEmail returns the Stripe customer id for an email, if one exists.
func GetCustomerIdByEmail(apiKey, email string) (string, bool, error) {
	body, err := get(apiKey, "/customers?limit=1&email="+url.QueryEscape(email))

	if err != nil {
		return "", false, err
	}

	var resp struct {
		Data []struct {
			Id string `json:"id"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return "", false, err
	}

	if len(resp.Data) == 0 {
		return "", false, nil
	}

	return resp.Data[0].Id, true, nil
}

// CreateBillingPortalSession creates a hosted Billing Portal session (where a
// customer manages or cancels their subscription) and returns its URL.
func CreateBillingPortalSession(apiKey, customerId, returnURL string) (string, error) {
	form := url.Values{}
	form.Set("customer", customerId)
	form.Set("return_url", returnURL)

	body, err := post(apiKey, "/billing_portal/sessions", form)

	if err != nil {
		return "", err
	}

	var resp struct {
		URL string `json:"url"`
	}

	if err := json.Unmarshal(body, &resp); err != nil {
		return "", err
	}

	if resp.URL == "" {
		return "", errors.New("stripe did not return a portal url")
	}

	return resp.URL, nil
}
