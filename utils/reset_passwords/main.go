package main

import (
	"tu/db"
	"log"
)

func main() {
	tx, cnx := db.BeginTransaction()
	defer cnx.Close()

	users, err := db.GetAllUserIdsQuery(tx)

	if err != nil {
		log.Printf("Error resetting passwords: %v\n", err)
		db.RollbackTransaction(err, tx)
		return
	}

	for i := 0; i < len(*users); i++ {
		err := db.UpdatePasswordByIdQuery(tx, (*users)[i], "password")

		if err != nil {
			log.Printf("Error resetting passwords: %v\n", err)
			db.RollbackTransaction(err, tx)
			return
		}

		err = db.ActivateUserQuery(tx, (*users)[i])

		if err != nil {
			log.Printf("Error resetting passwords: %v\n", err)
			db.RollbackTransaction(err, tx)
			return
		}
	}

	db.CommitTransaction(tx)
	log.Printf("Succesfully reset passwords!\n")
}
