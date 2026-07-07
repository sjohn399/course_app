package main

import (
	"os"
	"fmt"
	"log"
	"tu/db"
	"tu/utils"
	"slices"
	"github.com/google/uuid"
	"errors"
)

const SAM = "nineteenthbrumaire@gmail.com"
const DAVE = "hello.theoryunderground@gmail.com"

var ADMIN_EMAILS = [2]string{ SAM, DAVE }

func extractSubscriberLevel(productIds []string) string {
	currentLevel := ""
	levelsSlice := db.Levels[:]

	for i := 0; i < len(productIds); i++ {
		productId := productIds[i]

		if !slices.Contains(levelsSlice, productId) ||
			len(productId) < 1 ||
			currentLevel == db.PLATINUM && (productId == db.SILVER || productId == db.GOLD) || 
			currentLevel == db.GOLD && productId == db.SILVER {
			continue
		}

		currentLevel = productId
	}

	return currentLevel
}


func validateEnvs() bool {
	stripeKey := os.Getenv("STRIPE_KEY")

	if len(stripeKey) < 1 {
		log.Println("STRIPE_KEY not set.")
		return false;
	}

	return true;
}

func main() {	
	log.SetOutput(os.Stderr)
	log.SetFlags(log.Ldate | log.Ltime | log.Lshortfile)

	log.Println("Retrieving subscribers...\n")

	utils.LoadEnvironmentVariables(validateEnvs, "utils/subscriber_sync")

	allSubscribers, err := RetrieveSubscribers()
	adminEmailsSlice := ADMIN_EMAILS[:]

	if err != nil {
		log.Println("Failed to retrieve subscribers: ", err)
		return
	} else {
		log.Println("Subscribers retrieved\n")
	}

	errs := make([]error, 0)

	for i := 0; i < len(*allSubscribers); i++ {
		email := (*allSubscribers)[i].Email
		subscriptionId := extractSubscriberLevel((*allSubscribers)[i].ProductIds)

		if len(subscriptionId) < 1 {
			continue
		}

		tx, cnx := db.BeginTransaction()
		defer cnx.Close()

		user, err := db.GetUserByEmailQuery(tx, email)

		if err != nil {
			errs = append(errs, errors.New(fmt.Sprintf(`%v: %v`, email, err)))
		}

		if user.Id == 0 {
			user := db.User{
				Email: (*allSubscribers)[i].Email,
				Password: uuid.New().String(),
			}

			role := db.BasicRole

			if slices.Contains(adminEmailsSlice, user.Email) {
				role = db.AdminRole
			}
			
			_, err := db.CreateUser(tx, user, role, subscriptionId)

			if err != nil {
				errs = append(errs, errors.New(fmt.Sprintf(`%v: %v`, email, err)))
			}
		} else if user.SubscriptionStripeId != subscriptionId {
			err := db.UpdateUserSubscriptionLevelQuery(tx, user.Id, subscriptionId)

			if err != nil {
				errs = append(errs, errors.New(fmt.Sprintf(`%v: %v`, email, err)))
			}
		}

		db.CommitTransaction(tx)
	}	

	if len(errs) > 0 {
		log.Println("Failed to sync the following users:")
		for i := 0; i < len(errs); i++ {
			log.Println(errs[i])
		}
	}

	log.Println("Successfully synced.")
}
