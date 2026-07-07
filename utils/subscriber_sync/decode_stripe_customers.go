package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"fmt"
	"net/http"
	"io"
)

type StripeResponse struct {
    Data    []Customer `json:"data"`
    HasMore bool       `json:"has_more"`
}

type Customer struct {
    ID           string         `json:"id"`
    Email        string         `json:"email"`
    Subscriptions SubscriptionList `json:"subscriptions"`
}

type SubscriptionList struct {
    Data []Subscription `json:"data"`
}

type Subscription struct {
    Status string             `json:"status"`
    Items  SubscriptionItems  `json:"items"`
}

type SubscriptionItems struct {
    Data []SubscriptionItem `json:"data"`
}

type SubscriptionItem struct {
    Plan Plan `json:"plan"`
}

type Plan struct {
    Product string `json:"product"`
}

type Subscriber struct {
	CustomerId string
	Status string
	Email string
	ProductIds []string
}

func DecodeStripeCustomers(bytes []byte) (*[]Subscriber, bool, error) {
    var resp StripeResponse
    if err := json.Unmarshal(bytes, &resp); err != nil {
        return nil, false, err
    }

    subscribers := make([]Subscriber, 0, len(resp.Data))
    for _, c := range resp.Data {
        sub := Subscriber{
            CustomerId: c.ID,
            Email:      c.Email,
            Status:     "",
        }

        for _, s := range c.Subscriptions.Data {
            sub.Status = s.Status
            for _, item := range s.Items.Data {
              sub.ProductIds = append(sub.ProductIds, item.Plan.Product)
            }
        }
        subscribers = append(subscribers, sub)
    }

    return &subscribers, resp.HasMore, nil
}

func RetrieveSubscribers() (*[]Subscriber, error) {
	subscribers := make([]Subscriber, 0)

	client := &http.Client{}
	hasMore := true
	var startingAfter string

	for ;hasMore; {
		var url string

		if len(startingAfter) < 1 {
			url = `https://api.stripe.com/v1/customers?limit=100`
		} else {
			url = `https://api.stripe.com/v1/customers?limit=100&starting_after=` + startingAfter
		}

		req, err := http.NewRequest("GET", url, nil)

		if err != nil {
			log.Println("Request for customers from Stripe failed to initialize: ", err)
			return nil, err
		}

		req.Header.Add("Authorization", fmt.Sprintf("Bearer %v", os.Getenv("STRIPE_KEY")))

		resp, err := client.Do(req)

		if resp.StatusCode != 200 {
			log.Printf("Request Failed: %v\n", resp.StatusCode)
			return nil, errors.New("Network failure") 
		}

		bytes, err := io.ReadAll(resp.Body)
		defer resp.Body.Close()

		if err != nil {
			log.Println("Failed to read response body: ", err)
			return nil, err
		}

		currentSubs, hasMoreNow, err := DecodeStripeCustomers(bytes)
		hasMore = hasMoreNow

		if err != nil {
			log.Println("Failed to decode stripe customers into subscribers: ", err)
			return nil, err 
		}

		subscribers = append(subscribers, (*currentSubs)...)

		if len(*currentSubs) > 0 {
			startingAfter = (*currentSubs)[len(*currentSubs) - 1].CustomerId
		} else {
			startingAfter = ""
		}
	}

	return &subscribers, nil
}
