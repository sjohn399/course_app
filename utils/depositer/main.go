package main

import (
	"log"
	"tu/db"
	"fmt"
)

func main() {
	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	userIds, err := db.GetAllUserIdsQuery(tx)

	if err != nil {
		db.RollbackTransaction(err, tx)
		log.Fatal(fmt.Sprintf("Failed to get all users: %v", err))
		return
	}

	for _, userId := range (*userIds) {
		err := db.DepositMonthlyAmountBySubscriberLevel(tx, userId)

		if err != nil {
			db.RollbackTransaction(err, tx)
			log.Fatal(fmt.Sprintf("Failed to deposit for user %v: %v", userId, err))
			return
		}
	}

	db.CommitTransaction(tx)
}
